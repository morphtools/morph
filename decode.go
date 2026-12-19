package morph

import (
	"bytes"
	"encoding/json/jsontext"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxBody = 1 << 20

var (
	invalidInput     = Fail(400, "INVALID_INPUT", "Invalid input")
	tooLarge         = Fail(413, "PAYLOAD_TOO_LARGE", "Request body too large")
	unsupportedMedia = Fail(415, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
)

type field struct {
	index     []int
	source    string
	optional  bool
	fullRange bool // JSON string option or morph:"bigint" in a URL.
}

type object struct {
	fields   map[string]field
	body     bool
	required int
}

type input struct {
	object
	nested map[reflect.Type]object
	enums  map[string]map[string]bool
	params func(*http.Request, string) []string // Reads catch-all path fields.
}

// The generator checks model declarations. Index their wire names once,
// keeping the handler's schema read-only across concurrent requests.
func newInput(t reflect.Type, opts []Option) input {
	s := input{nested: make(map[reflect.Type]object), enums: make(map[string]map[string]bool)}
	for _, opt := range opts {
		if opt.params != nil {
			s.params = opt.params
			continue
		}
		s.enums[opt.path] = opt.values
	}
	s.object = s.describe(t)
	return s
}

// catchAll returns the wire name of a catch-all path field of t, if any.
func (s input) catchAll(t reflect.Type) string {
	for name, f := range s.fields {
		if f.source == "path" && t.FieldByIndex(f.index).Type.Kind() == reflect.Slice {
			return name
		}
	}
	return ""
}

func (s input) describe(t reflect.Type) object {
	o := object{fields: make(map[string]field)}
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() {
			continue
		}
		for _, source := range []string{"path", "query", "json"} {
			name, options, _ := strings.Cut(f.Tag.Get(source), ",")
			if name == "" || name == "-" {
				continue
			}
			optional := strings.Contains(","+options+",", ",omitempty,") || strings.Contains(","+options+",", ",omitzero,")
			fullRange := source == "json" && strings.Contains(","+options+",", ",string,") ||
				source != "json" && f.Tag.Get("morph") == "bigint"
			o.fields[name] = field{f.Index, source, optional, fullRange}
			if source == "json" {
				o.body = true
				if !optional {
					o.required++
				}
				typ := f.Type
				for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Array || typ.Kind() == reflect.Slice {
					typ = typ.Elem()
				}
				if typ.Kind() == reflect.Struct && typ != reflect.TypeFor[time.Time]() {
					if _, ok := s.nested[typ]; !ok {
						// Mark the type before descent in case generated code is stale.
						s.nested[typ] = object{}
						s.nested[typ] = s.describe(typ)
					}
				}
			}
			break
		}
	}
	return o
}

// decode reads the body up to one byte over the limit before it answers 413.
// Rejecting early on Content-Length, or closing the connection the way
// http.MaxBytesReader does, makes clients that are still sending the body see
// a connection reset instead of the 413 response.
func (s input) decode(r *http.Request, dst reflect.Value) error {
	var body []byte
	if r.Body != nil {
		data, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if len(data) > maxBody {
			return tooLarge
		}
		if err != nil {
			return invalidInput
		}
		body = data
	}
	// checkOrigin already rejects unsafe cross-origin browser requests, also
	// those with an empty body. This check adds defense in depth for a body: a
	// form or a no-cors fetch from another site cannot send application/json
	// without a CORS preflight. An empty body needs no Content-Type.
	if len(body) != 0 && !jsonMediaType(r.Header.Get("Content-Type")) {
		return unsupportedMedia
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return invalidInput
	}
	for key, values := range q {
		// A query list repeats its key once per item. A scalar takes one value.
		f := s.fields[key]
		if f.source != "query" || len(values) != 1 && dst.FieldByIndex(f.index).Kind() != reflect.Slice {
			return invalidInput
		}
	}
	for name, f := range s.fields {
		v := dst.FieldByIndex(f.index)
		var value string
		switch f.source {
		case "path":
			if v.Kind() == reflect.Slice {
				// Next.js matches [...name] only with one or more segments, and
				// [[...name]] also with none. ParamValues gives nil then.
				values := s.params(r, name)
				list := reflect.MakeSlice(v.Type(), len(values), len(values))
				for i, value := range values {
					if !segment(value) {
						return invalidInput
					}
					list.Index(i).SetString(value)
				}
				if len(values) > 0 {
					v.Set(list)
				}
				continue
			}
			value = r.PathValue(name)
			if !segment(value) {
				return invalidInput
			}
		case "query":
			if v.Kind() == reflect.Slice {
				// A missing key leaves the list nil.
				values := q[name]
				if len(values) == 0 {
					continue
				}
				list := reflect.MakeSlice(v.Type(), len(values), len(values))
				for i, value := range values {
					if !utf8.ValidString(value) || !scalar(list.Index(i), value, s.enums[name], false) {
						return invalidInput
					}
				}
				v.Set(list)
				continue
			}
			if !q.Has(name) {
				if v.Kind() == reflect.Pointer {
					continue
				}
				return invalidInput
			}
			value = q.Get(name)
		default:
			continue
		}
		if !utf8.ValidString(value) || !scalar(indirect(v), value, s.enums[name], f.fullRange) {
			return invalidInput
		}
	}
	if !s.body {
		if len(body) != 0 {
			return invalidInput
		}
		return nil
	}
	d := jsontext.NewDecoder(bytes.NewReader(body))
	if !s.readObject(d, dst, s.object, "") {
		return invalidInput
	}
	if _, err := d.ReadToken(); err != io.EOF {
		return invalidInput
	}
	return nil
}

// segment reports whether a path value is a valid URL segment.
func segment(value string) bool {
	return value != "" && value != "." && value != ".." && utf8.ValidString(value)
}

// jsonMediaType accepts application/json with no parameter other than
// charset=utf-8.
func jsonMediaType(header string) bool {
	media, params, err := mime.ParseMediaType(header)
	if err != nil || media != "application/json" {
		return false
	}
	for name, value := range params {
		if name != "charset" || !strings.EqualFold(value, "utf-8") {
			return false
		}
	}
	return true
}

func indirect(v reflect.Value) reflect.Value {
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		return v.Elem()
	}
	return v
}

// jsontext rejects duplicate names and invalid Unicode. Count only required
// members so absent optional fields remain distinct from explicit nulls.
func (s input) readObject(d *jsontext.Decoder, v reflect.Value, o object, prefix string) bool {
	start, err := d.ReadToken()
	if err != nil || start.Kind() != '{' {
		return false
	}
	remaining := o.required
	for {
		key, err := d.ReadToken()
		if err != nil {
			return false
		}
		if key.Kind() == '}' {
			return remaining == 0
		}
		name := key.String()
		f := o.fields[name]
		if f.source != "json" || f.optional && d.PeekKind() == 'n' {
			return false
		}
		if !f.optional {
			remaining--
		}
		if !s.readValue(d, v.FieldByIndex(f.index), prefix+name, f.fullRange) {
			return false
		}
	}
}

// maxSafe is the largest integer that JavaScript numbers hold exactly, 2^53-1.
const maxSafe = 1<<53 - 1

func (s input) readValue(d *jsontext.Decoder, v reflect.Value, path string, quoted bool) bool {
	if d.PeekKind() == 'n' {
		_, err := d.ReadToken()
		return err == nil && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Slice)
	}
	v = indirect(v)
	switch v.Kind() {
	case reflect.Struct:
		if v.Type() != reflect.TypeFor[time.Time]() {
			return s.readObject(d, v, s.nested[v.Type()], path+".")
		}
	case reflect.Array, reflect.Slice:
		start, err := d.ReadToken()
		if err != nil || start.Kind() != '[' {
			return false
		}
		slice := v.Kind() == reflect.Slice
		if slice {
			v.Set(reflect.MakeSlice(v.Type(), 0, 0))
		}
		i := 0
		for d.PeekKind() != ']' {
			if slice {
				v.Set(reflect.Append(v, reflect.Zero(v.Type().Elem())))
			}
			if i >= v.Len() || !s.readValue(d, v.Index(i), path, false) {
				return false
			}
			i++
		}
		_, err = d.ReadToken()
		return err == nil && i == v.Len()
	}
	token, err := d.ReadToken()
	if err != nil {
		return false
	}
	switch {
	case quoted || v.Kind() == reflect.String || v.Kind() == reflect.Struct:
		if token.Kind() != '"' {
			return false
		}
	case v.Kind() == reflect.Bool:
		if token.Kind() != 't' && token.Kind() != 'f' {
			return false
		}
	default:
		if token.Kind() != '0' {
			return false
		}
	}
	return scalar(v, token.String(), s.enums[path], quoted)
}

var (
	// The JSON number grammar. It covers every String(n) of a finite number in JavaScript.
	number    = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
	timestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)
)

func scalar(v reflect.Value, text string, allowed map[string]bool, fullRange bool) bool {
	switch v.Kind() {
	case reflect.String:
		if allowed != nil && !allowed[text] {
			return false
		}
		v.SetString(text)
	case reflect.Bool:
		if text != "true" && text != "false" {
			return false
		}
		v.SetBool(text == "true")
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := strconv.ParseInt(text, 10, v.Type().Bits())
		if err != nil || strconv.FormatInt(n, 10) != text || !fullRange && (n < -maxSafe || n > maxSafe) {
			return false
		}
		v.SetInt(n)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := strconv.ParseUint(text, 10, v.Type().Bits())
		if err != nil || strconv.FormatUint(n, 10) != text || !fullRange && n > maxSafe {
			return false
		}
		v.SetUint(n)
	case reflect.Float32, reflect.Float64:
		if !number.MatchString(text) {
			return false
		}
		// Round once at the destination precision. ParseFloat reports overflow
		// but silently rounds underflow to zero, so check the significand.
		n, err := strconv.ParseFloat(text, v.Type().Bits())
		if err != nil {
			return false
		}
		if n == 0 {
			if i := strings.IndexAny(text, "eE"); i >= 0 {
				text = text[:i]
			}
			if strings.ContainsAny(text, "123456789") {
				return false
			}
		}
		v.SetFloat(n)
	case reflect.Struct:
		if v.Type() != reflect.TypeFor[time.Time]() || !timestamp.MatchString(text) {
			return false
		}
		t, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			return false
		}
		v.Set(reflect.ValueOf(t))
	default:
		return false
	}
	return true
}
