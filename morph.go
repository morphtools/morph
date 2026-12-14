// Package morph adapts typed Go operations to HTTP handlers.
package morph

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
)

// Option configures input decoding for a handler.
type Option struct {
	path   string
	values map[string]bool
}

// Enum restricts a string to the given values. Use dotted wire names,
// starting at the input field and omitting array indices.
func Enum(path string, values ...string) Option {
	allowed := make(map[string]bool, len(values))
	for _, v := range values {
		allowed[v] = true
	}
	return Option{path, allowed}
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

// ContextHandler adapts a context operation with input.
func ContextHandler[I, O any](fn func(*Context, I) (O, error), opts ...Option) http.Handler {
	schema := newInput(reflect.TypeFor[I](), opts)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in I
		if err := schema.decode(r, reflect.ValueOf(&in).Elem()); err != nil {
			WriteError(w, err)
			return
		}
		if v, ok := any(in).(interface{ Validate() error }); ok {
			if err := v.Validate(); err != nil {
				writeError(w, err, schema.fields)
				return
			}
		}
		ctx := &Context{Context: r.Context(), Request: r, status: http.StatusOK, headers: make(http.Header)}
		out, err := fn(ctx, in)
		if ctx.invalid {
			WriteError(w, nil)
			return
		}
		if err != nil {
			writeError(w, err, schema.fields)
			return
		}
		data, err := json.Marshal(out)
		if err != nil {
			WriteError(w, nil)
			return
		}
		for name, values := range ctx.headers {
			if name == "Set-Cookie" {
				for _, v := range values {
					w.Header().Add(name, v)
				}
			} else {
				w.Header().Set(name, values[0])
			}
		}
		writeJSON(w, ctx.status, data)
	})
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

// WriteError writes an application failure or a sanitized internal error.
// Middleware has no input schema against which to check field errors.
func WriteError(w http.ResponseWriter, err error) { writeError(w, err, nil) }

func writeError(w http.ResponseWriter, err error, fields map[string]field) {
	var e *publicError
	if !errors.As(err, &e) || e.status < 400 || e.status > 599 || e.Code == "" ||
		(e.Code == "VALIDATION_FAILED" && (e.status != 422 || e.Field == "" || fields[e.Field].source == "")) {
		e = &publicError{status: 500, Code: "INTERNAL_ERROR", Message: "Internal server error"}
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
