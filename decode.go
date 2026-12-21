package morph

import (
	"bytes"
	"encoding"
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"io"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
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
	shape     *shape
}

type shapeKind uint8

const (
	scalarShape shapeKind = iota // A string, bool, number or time.Time, which scalar reads.
	textShape                    // UnmarshalText reads a string.
	codecShape                   // morph:"string": the JSON methods of the type read a string.
	rawShape                     // json.RawMessage
	bytesShape                   // []byte as base64
	listShape                    // A slice or an array.
	mapShape
	structShape
)

// shape tells how to read a Go type. A pointer has the shape of its element.
type shape struct {
	kind     shapeKind
	enum     map[string]bool // The allowed values of a string enum, or nil.
	key      *shape
	elem     *shape
	fields   map[string]field
	body     bool
	required int
}

type input struct {
	*shape
	params func(*http.Request, string) []string // Reads catch-all path fields.
}

// The generator checks model declarations. Index their wire names once,
// keeping the handler's schema read-only across concurrent requests.
func newInput(t reflect.Type, opts []Option) input {
	s := input{shape: &shape{kind: structShape, fields: make(map[string]field)}}
	b := shapeBuilder{enums: make(map[string]map[string]bool), seen: map[reflect.Type]*shape{t: s.shape}}
	for _, opt := range opts {
		if opt.params != nil {
			s.params = opt.params
			continue
		}
		b.enums[opt.path] = opt.values
	}
	b.addFields(s.shape, t, nil, "")
	return s
}

// catchAll returns the wire name of a catch-all path field, if any.
func (s input) catchAll() string {
	for name, f := range s.fields {
		if f.source == "path" && f.shape.kind == listShape {
			return name
		}
	}
	return ""
}

// shapeBuilder describes each struct and named collection once, at its first
// occurrence in declaration order. The path of that occurrence finds the enum
// values for all occurrences, as the generator emits a recursive model once.
type shapeBuilder struct {
	enums map[string]map[string]bool
	seen  map[reflect.Type]*shape
}

// addFields adds the wire fields of the struct t to s. It flattens embedded
// structs itself: reflect.VisibleFields hides a field when an outer field has
// the same Go name, but encoding/json compares only wire names.
func (b shapeBuilder) addFields(s *shape, t reflect.Type, index []int, prefix string) {
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Tag.Get("json") == "-" {
			continue
		}
		at := append(slices.Clone(index), i)
		source, name, options := wireName(f.Tag)
		if name == "" && f.Anonymous && f.Type.Kind() == reflect.Struct {
			b.addFields(s, f.Type, at, prefix)
			continue
		}
		if name == "" || !f.IsExported() {
			continue
		}
		wire := field{index: at, source: source}
		if source == "json" {
			wire.optional = strings.Contains(options, ",omitempty,") || strings.Contains(options, ",omitzero,")
			wire.fullRange = strings.Contains(options, ",string,")
			if f.Tag.Get("morph") == "string" {
				wire.shape = &shape{kind: codecShape}
			} else {
				wire.shape = b.jsonShape(f.Type, prefix+name)
			}
			s.body = true
			if !wire.optional {
				s.required++
			}
		} else {
			wire.fullRange = f.Tag.Get("morph") == "bigint"
			wire.shape = b.urlShape(f.Type, prefix+name)
		}
		s.fields[name] = wire
	}
}

// wireName reads the source tag of a field. name is empty without one, and
// options has a comma on both sides of each option.
func wireName(tag reflect.StructTag) (source, name, options string) {
	for _, source := range []string{"path", "query", "json"} {
		if name, options, _ := strings.Cut(tag.Get(source), ","); name != "" {
			return source, name, "," + options + ","
		}
	}
	return "", "", ""
}

func (b shapeBuilder) jsonShape(t reflect.Type, path string) *shape {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if s, ok := b.seen[t]; ok {
		return s
	}
	s := &shape{enum: b.enums[path]}
	switch {
	case t == reflect.TypeFor[json.RawMessage]():
		s.kind = rawShape
	case t == reflect.TypeFor[time.Time]():
	case isText(t) && !hasJSONMethod(t):
		s.kind = textShape
	case t.Kind() == reflect.Slice && t.Elem() == reflect.TypeFor[byte]():
		s.kind = bytesShape
	case t.Kind() == reflect.Struct:
		s.kind, s.fields = structShape, make(map[string]field)
		b.seen[t] = s
		b.addFields(s, t, nil, path+".")
	case t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map:
		// Only a named collection can contain itself.
		if t.Name() != "" {
			b.seen[t] = s
		}
		if t.Kind() == reflect.Map {
			s.kind = mapShape
			s.key = b.jsonShape(t.Key(), path+",key")
			path += ",value"
		} else {
			s.kind = listShape
		}
		s.elem = b.jsonShape(t.Elem(), path)
	}
	return s
}

// urlShape describes a path or query field: a scalar or a list of scalars.
func (b shapeBuilder) urlShape(t reflect.Type, path string) *shape {
	s := &shape{enum: b.enums[path]}
	switch {
	case isText(t) || t.Kind() == reflect.Pointer && isText(t.Elem()):
		s.kind = textShape
	case t.Kind() == reflect.Slice:
		s.kind = listShape
		s.elem = &shape{enum: s.enum}
		if isText(t.Elem()) {
			s.elem.kind = textShape
		}
	}
	return s
}

// isText reports whether UnmarshalText reads t. time.Time has a stricter format.
func isText(t reflect.Type) bool {
	return t != reflect.TypeFor[time.Time]() && reflect.PointerTo(t).Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
}

func hasJSONMethod(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(reflect.TypeFor[json.Marshaler]()) || p.Implements(reflect.TypeFor[json.Unmarshaler]()) ||
		p.Implements(reflect.TypeFor[jsonv2.MarshalerTo]()) || p.Implements(reflect.TypeFor[jsonv2.UnmarshalerFrom]())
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
		if f.source != "query" || len(values) != 1 && f.shape.kind != listShape {
			return invalidInput
		}
	}
	for name, f := range s.fields {
		v := dst.FieldByIndex(f.index)
		var value string
		switch f.source {
		case "path":
			if f.shape.kind == listShape {
				// Next.js matches [...name] only with one or more segments, and
				// [[...name]] also with none. ParamValues gives nil then.
				values := s.params(r, name)
				list := reflect.MakeSlice(v.Type(), len(values), len(values))
				for i, value := range values {
					if !segment(value) || !f.shape.elem.set(list.Index(i), value, false) {
						return invalidInput
					}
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
			if f.shape.kind == listShape {
				// A missing key leaves the list nil.
				values := q[name]
				if len(values) == 0 {
					continue
				}
				list := reflect.MakeSlice(v.Type(), len(values), len(values))
				for i, value := range values {
					if !utf8.ValidString(value) || !f.shape.elem.set(list.Index(i), value, false) {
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
		if !utf8.ValidString(value) || !f.shape.set(indirect(v), value, f.fullRange) {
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
	if !s.readObject(d, dst) {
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
func (s *shape) readObject(d *jsontext.Decoder, v reflect.Value) bool {
	start, err := d.ReadToken()
	if err != nil || start.Kind() != '{' {
		return false
	}
	remaining := s.required
	for {
		key, err := d.ReadToken()
		if err != nil {
			return false
		}
		if key.Kind() == '}' {
			return remaining == 0
		}
		f := s.fields[key.String()]
		// An explicit null is a value only for json.RawMessage.
		if f.source != "json" || f.optional && f.shape.kind != rawShape && d.PeekKind() == 'n' {
			return false
		}
		if !f.optional {
			remaining--
		}
		if !f.shape.readValue(d, v.FieldByIndex(f.index), f.fullRange) {
			return false
		}
	}
}

// readMap reads keys as JSON strings. jsontext rejects equal names, and
// readMap also rejects two names for one Go key, such as a UUID in upper and
// in lower case.
func (s *shape) readMap(d *jsontext.Decoder, v reflect.Value) bool {
	start, err := d.ReadToken()
	if err != nil || start.Kind() != '{' {
		return false
	}
	v.Set(reflect.MakeMap(v.Type()))
	// SetMapIndex copies the key and the value, so each entry can reuse them.
	key := reflect.New(v.Type().Key()).Elem()
	elem := reflect.New(v.Type().Elem()).Elem()
	for {
		name, err := d.ReadToken()
		if err != nil {
			return false
		}
		if name.Kind() == '}' {
			return true
		}
		key.SetZero()
		elem.SetZero()
		if !s.key.set(key, name.String(), true) || v.MapIndex(key).IsValid() || !s.elem.readValue(d, elem, false) {
			return false
		}
		v.SetMapIndex(key, elem)
	}
}

func (s *shape) readList(d *jsontext.Decoder, v reflect.Value) bool {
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
		if i >= v.Len() || !s.elem.readValue(d, v.Index(i), false) {
			return false
		}
		i++
	}
	_, err = d.ReadToken()
	return err == nil && i == v.Len()
}

func (s *shape) readValue(d *jsontext.Decoder, v reflect.Value, quoted bool) bool {
	if s.kind == rawShape {
		raw, err := d.ReadValue()
		if err != nil {
			return false
		}
		indirect(v).SetBytes(raw.Clone())
		return true
	}
	if d.PeekKind() == 'n' {
		_, err := d.ReadToken()
		return err == nil && (v.Kind() == reflect.Pointer || s.kind == bytesShape || s.kind == mapShape ||
			s.kind == listShape && v.Kind() == reflect.Slice)
	}
	v = indirect(v)
	switch s.kind {
	case structShape:
		return s.readObject(d, v)
	case mapShape:
		return s.readMap(d, v)
	case listShape:
		return s.readList(d, v)
	case codecShape:
		if d.PeekKind() != '"' {
			return false
		}
		raw, err := d.ReadValue()
		return err == nil && jsonv2.Unmarshal(raw, v.Addr().Interface(), json.DefaultOptionsV1()) == nil
	}
	token, err := d.ReadToken()
	if err != nil {
		return false
	}
	switch {
	case quoted || s.kind != scalarShape || v.Kind() == reflect.String || v.Kind() == reflect.Struct:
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
	return s.set(v, token.String(), quoted)
}

// set stores the text of a JSON scalar, a map key or a URL value in v.
func (s *shape) set(v reflect.Value, text string, fullRange bool) bool {
	if s.enum != nil && !s.enum[text] {
		return false
	}
	switch s.kind {
	case scalarShape:
		return scalar(v, text, fullRange)
	case textShape:
		u, ok := v.Addr().Interface().(encoding.TextUnmarshaler)
		return ok && u.UnmarshalText([]byte(text)) == nil
	case bytesShape:
		// Strict rejects trailing bits but skips line breaks, which make the text longer.
		data, err := base64.StdEncoding.Strict().DecodeString(text)
		if err != nil || base64.StdEncoding.EncodedLen(len(data)) != len(text) {
			return false
		}
		v.SetBytes(data)
		return true
	}
	return false
}

// maxSafe is the largest integer that JavaScript numbers hold exactly, 2^53-1.
const maxSafe = 1<<53 - 1

var (
	// The JSON number grammar. It covers every String(n) of a finite number in JavaScript.
	number    = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)
	timestamp = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)
)

func scalar(v reflect.Value, text string, fullRange bool) bool {
	switch v.Kind() {
	case reflect.String:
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
