// Package morph adapts typed Go operations to HTTP handlers.
package morph

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"runtime/debug"
	"strconv"
	"strings"
	"unicode"
)

// Option configures input decoding for a handler. Generated route.go files
// create options. Application code does not need them.
type Option struct {
	path   string
	values map[string]bool
	params func(*http.Request, string) []string
}

// Enum restricts a string to the given values. Use dotted wire names,
// starting at the input field and omitting array indices. After the name of a
// map, ",key" selects its keys and ",value" its values, such as
// "meta,value.status". A type that occurs more than once in the input uses the
// path of its first occurrence in declaration order. Generated route.go files
// call Enum for string enum types. Application code does not need it.
func Enum(path string, values ...string) Option {
	allowed := make(map[string]bool, len(values))
	for _, v := range values {
		allowed[v] = true
	}
	return Option{path: path, values: allowed}
}

// PathValues reads catch-all path fields, such as Slug []string `path:"slug"`,
// with fn. Generated route.go files pass the ParamValues helper that Next.js
// generates in each route package: it keeps an encoded slash inside a segment
// apart from the slash between segments, which r.PathValue joins. Application
// code does not need this option, except to call such a handler without
// Next.js, for example in a test.
func PathValues(fn func(r *http.Request, name string) []string) Option {
	return Option{params: fn}
}

// Handler adapts a request operation with input.
func Handler[I, O any](fn func(*http.Request, I) (O, error), opts ...Option) http.Handler {
	return ContextHandler(func(c *Context, in I) (O, error) { return fn(c.Request, in) }, opts...)
}

// Handler0 adapts a request operation without input.
func Handler0[O any](fn func(*http.Request) (O, error), opts ...Option) http.Handler {
	return ContextHandler0(func(c *Context) (O, error) { return fn(c.Request) }, opts...)
}

// ContextHandler0 adapts a context operation without input.
func ContextHandler0[O any](fn func(*Context) (O, error), opts ...Option) http.Handler {
	return ContextHandler(func(c *Context, _ struct{}) (O, error) { return fn(c) }, opts...)
}

type validator interface{ Validate() error }

// ContextHandler adapts a context operation with input. It panics when the
// input type has a Validate method only on its pointer receiver, because
// Morph would never call that method, and when the input has a catch-all path
// field without the PathValues option.
func ContextHandler[I, O any](fn func(*Context, I) (O, error), opts ...Option) http.Handler {
	t := reflect.TypeFor[I]()
	v := reflect.TypeFor[validator]()
	if !t.Implements(v) && reflect.PointerTo(t).Implements(v) {
		panic(fmt.Sprintf("morph: %v declares Validate on a pointer receiver; use a value receiver: func (in %v) Validate() error", t, t))
	}
	schema := newInput(t, opts)
	if name := schema.catchAll(); name != "" && schema.params == nil {
		panic(fmt.Sprintf("morph: %v has the catch-all path field %q; pass morph.PathValues(ParamValues)", t, name))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &Context{Context: r.Context(), Request: r}
		data, err := run(c, schema, fn)
		if err != nil {
			if e, misused := public(err, schema.fields); misused {
				logf(r, "cannot send error %q with status %d and field %q, sent 500", e.Code, e.status, e.Field)
			}
			writeError(w, err, schema.fields)
			return
		}
		for name, values := range c.headers {
			if name == "Set-Cookie" {
				for _, v := range values {
					w.Header().Add(name, v)
				}
			} else {
				w.Header().Set(name, values[0])
			}
		}
		writeJSON(w, c.statusCode(), data)
	})
}

var errInternal = errors.New("morph: internal error")

// run decodes, validates and calls the operation. It turns a panic into an
// internal error, so the caller always gets a JSON response.
func run[I, O any](c *Context, schema input, fn func(*Context, I) (O, error)) (data []byte, err error) {
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		if p == http.ErrAbortHandler {
			panic(p)
		}
		logf(c.Request, "panic: %s\n%s", printable(fmt.Sprint(p)), debug.Stack())
		data, err = nil, errInternal
	}()
	if err := checkOrigin(c.Request); err != nil {
		return nil, err
	}
	var in I
	if err := schema.decode(c.Request, reflect.ValueOf(&in).Elem()); err != nil {
		return nil, err
	}
	if v, ok := any(in).(validator); ok {
		if err := v.Validate(); err != nil {
			return nil, err
		}
	}
	out, err := fn(c, in)
	if c.problem != "" {
		logf(c.Request, "%s, sent 500", c.problem)
		return nil, errInternal
	}
	if err != nil {
		return nil, err
	}
	// v1 semantics, but a nil slice is [] and a nil map is {}, so their TypeScript types have no null.
	data, err = jsonv2.Marshal(out, resultOptions)
	if err != nil {
		logf(c.Request, "cannot encode the result as JSON, sent 500: %s", printable(err.Error()))
		return nil, errInternal
	}
	return data, nil
}

var resultOptions = jsonv2.JoinOptions(json.DefaultOptionsV1(), jsontext.AllowDuplicateNames(false), jsonv2.FormatNilSliceAsNull(false), jsonv2.FormatNilMapAsNull(false))

func logf(r *http.Request, format string, args ...any) {
	log.Printf("morph: %s %s: %s", printable(r.Method), printable(r.URL.Path), fmt.Sprintf(format, args...))
}

// printable quotes text from the request or the operation when it contains
// control characters, so it cannot forge log lines or terminal escapes.
func printable(s string) string {
	if strings.IndexFunc(s, unicode.IsControl) < 0 {
		return s
	}
	return strconv.Quote(s)
}

type publicError struct {
	status  int
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func (e *publicError) Error() string { return e.Message }

// Fail declares an HTTP failure with a public code and message.
func Fail(status int, code, message string) error {
	return &publicError{status: status, Code: code, Message: message}
}

// Invalid identifies a validation failure on a top-level wire field.
func Invalid(field, message string) error {
	return &publicError{status: 422, Code: "VALIDATION_FAILED", Field: field, Message: message}
}

// ErrorStatus returns the status and code that Morph sends for an error made
// by Fail or Invalid, also when it is wrapped with %w. ok is false for any
// other error and for a Fail with a status outside 400-599 or an empty code:
// Morph sends those as 500 INTERNAL_ERROR. ErrorStatus cannot see the input
// type, so it does not check that the field of an Invalid error exists.
func ErrorStatus(err error) (status int, code string, ok bool) {
	var e *publicError
	if !errors.As(err, &e) || e.status < 400 || e.status > 599 || e.Code == "" ||
		(e.Code == "VALIDATION_FAILED" && (e.status != 422 || e.Field == "")) {
		return 0, "", false
	}
	return e.status, e.Code, true
}

// WriteError writes an application failure or a sanitized internal error.
// Middleware has no input schema against which to check field errors, so an
// Invalid error is sent as a 500 and logged.
func WriteError(w http.ResponseWriter, err error) {
	if e, misused := public(err, nil); misused {
		log.Printf("morph: WriteError cannot send error %q with status %d and field %q, sent 500", e.Code, e.status, e.Field)
	}
	writeError(w, err, nil)
}

var internalError = &publicError{status: 500, Code: "INTERNAL_ERROR", Message: "Internal server error"}

// public returns the error to send. misused reports an error made by Fail or
// Invalid that Morph cannot send: a status outside 400 to 599, an empty code,
// or a validation failure on an unknown field. The returned error is then the
// original one, so that the caller can describe it.
func public(err error, fields map[string]field) (e *publicError, misused bool) {
	if !errors.As(err, &e) {
		return internalError, false
	}
	if e.status < 400 || e.status > 599 || e.Code == "" ||
		(e.Code == "VALIDATION_FAILED" && (e.status != 422 || e.Field == "" || fields[e.Field].source == "")) {
		return e, true
	}
	return e, false
}

func writeError(w http.ResponseWriter, err error, fields map[string]field) {
	e, misused := public(err, fields)
	if misused {
		e = internalError
	}
	data, _ := json.Marshal(struct {
		Error *publicError `json:"error"`
	}{e})
	writeJSON(w, e.status, data)
}

func writeJSON(w http.ResponseWriter, status int, data []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	w.Write(data)
}
