package morph_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"log"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/morphtools/morph"
)

func serve(h http.Handler, query, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("PATCH", "/posts/p1?"+query, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.SetPathValue("id", path)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// captureLog collects the standard logger output for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	return &buf
}

func check(t *testing.T, w *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if w.Code != status || w.Header().Get("Content-Type") != "application/json" || strings.TrimSpace(w.Body.String()) != body {
		t.Fatalf("got %d %v %q, want %d %q", w.Code, w.Header(), w.Body.String(), status, body)
	}
}

const bad = `{"error":{"code":"INVALID_INPUT","message":"Invalid input"}}`
const internal = `{"error":{"code":"INTERNAL_ERROR","message":"Internal server error"}}`

type state string
type filter struct {
	ID     state   `path:"id"`
	State  *state  `query:"state"`
	Flag   bool    `query:"flag"`
	Count  int8    `query:"count"`
	Total  uint64  `query:"total" morph:"bigint"`
	Ratio  float64 `query:"ratio"`
	Search string  `query:"q"`
}

func TestURL(t *testing.T) {
	calls := 0
	h := morph.Handler(func(r *http.Request, in filter) (string, error) {
		calls++
		if in.ID != "a/b" || in.Flag || in.Count != -128 || in.Total != math.MaxUint64 || in.Ratio != -0.025 || in.Search != "" {
			t.Errorf("%+v", in)
		}
		if calls == 1 && in.State != nil || calls == 2 && (in.State == nil || *in.State != "ok") {
			t.Errorf("state %v", in.State)
		}
		return "ok", nil
	}, morph.Enum("id", "a/b"), morph.Enum("state", "ok"))
	const q = "flag=false&count=-128&total=18446744073709551615&ratio=-2.5e-2&q="
	check(t, serve(h, q, "a/b", ""), 200, `"ok"`)
	check(t, serve(h, q+"&state=ok", "a/b", ""), 200, `"ok"`)
	for _, extra := range []string{"&Q=", "&flag=false", "&%71=", "&state=no", "&state=", "&state=%zz", "&state=x;y", "&id=x"} {
		check(t, serve(h, q+extra, "a/b", ""), 400, bad)
	}
	for old, values := range map[string][]string{
		"false":                {"False", "0", "TRUE", "null", ""},
		"-128":                 {"-129", "128", "01", "-0", "%2B1", "1.0", "1e1"},
		"18446744073709551615": {"18446744073709551616", "-1", "00"},
		"-2.5e-2":              {"NaN", "Inf", "1e400", "0x1p2", "1_0"},
		"&q=":                  {"", "&q=%ff"},
	} {
		for _, v := range values {
			check(t, serve(h, strings.Replace(q, old, v, 1), "a/b", ""), 400, bad)
		}
	}
	check(t, serve(h, q, "other", ""), 400, bad)
	check(t, serve(h, q, "a/b", "{}"), 400, bad)
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestFloat(t *testing.T) {
	type input struct {
		Ratio float64 `query:"ratio"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (float64, error) { return in.Ratio, nil })
	for text, want := range map[string]string{
		"0": "0", "-0": "-0", "0.1": "0.1", "-2.5e-2": "-0.025", "1E5": "100000", "1e%2B21": "1e+21",
		"5e-324": "5e-324", "1.7976931348623157e308": "1.7976931348623157e+308", "0e-400": "0", "0.000e5": "0",
	} {
		check(t, serve(h, "ratio="+text, "", ""), 200, want)
	}
	for _, text := range []string{
		"", ".5", "5.", "%2B1", "01", "-01", "00.5", "1.e1", "1e", "1e%2B", "-", "0x10", "1_0",
		"NaN", "Infinity", "-Infinity", "1e400", "-1e400", "1e-400", "2e-324", "0.0000001e-400", "%201",
	} {
		check(t, serve(h, "ratio="+text, "", ""), 400, bad)
	}
	type body struct {
		Ratio float64 `json:"ratio"`
	}
	b := morph.Handler(func(_ *http.Request, in body) (float64, error) { return in.Ratio, nil })
	check(t, serve(b, "", "", `{"ratio":5e-324}`), 200, "5e-324")
	for _, text := range []string{"1e-400", "-1e-400", "1e400"} {
		check(t, serve(b, "", "", `{"ratio":`+text+`}`), 400, bad)
	}
}

func TestFloat32Underflow(t *testing.T) {
	type input struct {
		Q float32 `query:"q"`
		F float32 `json:"f"`
	}
	h := morph.Handler(func(_ *http.Request, in input) ([2]float32, error) {
		return [2]float32{in.Q, in.F}, nil
	})
	for text, want := range map[string]string{
		"0e-400": "0", "-0.00E-10": "-0", "1e-45": "1e-45", "-1e-45": "-1e-45",
		"7.006492321624087e-46": "1e-45",
	} {
		check(t, serve(h, "q="+text, "", `{"f":`+text+`}`), 200, "["+want+","+want+"]")
	}
	for _, text := range []string{"1e-46", "-1e-46", "1E-400", "7.006492321624085e-46"} {
		check(t, serve(h, "q="+text, "", `{"f":0}`), 400, bad)
		check(t, serve(h, "q=0", "", `{"f":`+text+`}`), 400, bad)
	}
}

func TestContentType(t *testing.T) {
	h := morph.Handler(func(_ *http.Request, in change) (string, error) { return in.Title, nil })
	none := morph.Handler0(func(*http.Request) (bool, error) { return true, nil })
	send := func(h http.Handler, contentType, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if contentType != "-" {
			r.Header.Set("Content-Type", contentType)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const unsupported = `{"error":{"code":"UNSUPPORTED_MEDIA_TYPE","message":"Content-Type must be application/json"}}`
	for _, contentType := range []string{"application/json", "Application/JSON", "application/json; charset=utf-8", `application/json;charset="UTF-8"`} {
		check(t, send(h, contentType, `{"title":"ok"}`), 200, `"ok"`)
	}
	for _, contentType := range []string{
		"-", "", "text/plain", "text/plain; charset=utf-8", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x",
		"application/json; charset=latin1", "application/json; x=1", "application/jsonx", "application/*", "*/*",
	} {
		check(t, send(h, contentType, `{"title":"ok"}`), 415, unsupported)
	}
	// An empty body needs no Content-Type, so the body check runs.
	check(t, send(h, "text/plain", ""), 400, bad)
	check(t, send(none, "text/plain", ""), 200, "true")
	check(t, send(none, "-", ""), 200, "true")
	check(t, send(none, "text/plain", "{}"), 415, unsupported)
	check(t, send(none, "application/json", "{}"), 400, bad)
}

func TestPath(t *testing.T) {
	type input struct {
		ID string `path:"id"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (string, error) { return in.ID, nil })
	for _, path := range []string{"", ".", "..", "\xff"} {
		check(t, serve(h, "", path, ""), 400, bad)
	}
	check(t, serve(h, "", "%20", ""), 200, `"%20"`)
	type number struct {
		ID int64 `path:"id" morph:"bigint"`
	}
	n := morph.Handler(func(_ *http.Request, in number) (bool, error) { return in.ID == math.MinInt64, nil })
	check(t, serve(n, "", "-9223372036854775808", ""), 200, "true")
	for _, path := range []string{"01", "+1", "-0", "9223372036854775808"} {
		check(t, serve(n, "", path, ""), 400, bad)
	}
}

func TestNamedURLIntegers(t *testing.T) {
	type ID uint64
	type Limit int64
	type input struct {
		ID    ID     `path:"id"`
		Limit *Limit `query:"limit"`
		Exact ID     `query:"exact" morph:"bigint"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (bool, error) {
		return in.ID == 9007199254740991 && *in.Limit == -9007199254740991 && in.Exact == math.MaxUint64, nil
	})
	const query = "limit=-9007199254740991&exact=18446744073709551615"
	check(t, serve(h, query, "9007199254740991", ""), 200, "true")
	for _, id := range []string{"-1", "9007199254740992", "18446744073709551615"} {
		check(t, serve(h, query, id, ""), 400, bad)
	}
	for _, limit := range []string{"-9007199254740992", "9007199254740992", "01", "1.0", "1e1", "-0"} {
		check(t, serve(h, "limit="+limit+"&exact=0", "0", ""), 400, bad)
	}
}

// paramValues stands in for the ParamValues helper that Next.js generates in a
// route package for /docs/[[...slug]]. It decodes each segment on its own.
func paramValues(r *http.Request, name string) []string {
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/docs/")
	if name != "slug" || !ok {
		return nil
	}
	var values []string
	for _, segment := range strings.Split(rest, "/") {
		value, err := url.PathUnescape(segment)
		if err != nil {
			panic(err)
		}
		values = append(values, value)
	}
	return values
}

func TestCatchAll(t *testing.T) {
	type params struct {
		Slug []string `path:"slug"`
	}
	type input struct {
		params
		Lang string `query:"lang"`
	}
	h := morph.Handler(func(_ *http.Request, in input) ([]string, error) {
		if in.Lang != "en" {
			t.Errorf("%+v", in)
		}
		return in.Slug, nil
	}, morph.PathValues(paramValues))
	get := func(target string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", target, nil)
		// r.PathValue joins the segments and cannot tell an encoded slash apart.
		r.SetPathValue("slug", "ignored")
		h.ServeHTTP(w, r)
		return w
	}
	for target, body := range map[string]string{
		"/docs/a/b?lang=en":        `["a","b"]`,
		"/docs/a%2Fb/c?lang=en":    `["a/b","c"]`,
		"/docs/%C3%A9%20x?lang=en": `["é x"]`,
		"/docs?lang=en":            "[]",
	} {
		check(t, get(target), 200, body)
	}
	for _, target := range []string{"/docs/a//b", "/docs/./a", "/docs/a/..", "/docs/%2E%2E", "/docs/%ff", "/docs/a/"} {
		check(t, get(target+"?lang=en"), 400, bad)
	}
}

func TestCatchAllNeedsPathValues(t *testing.T) {
	type input struct {
		Slug []string `path:"slug"`
	}
	defer func() {
		want := `morph: morph_test.input has the catch-all path field "slug"; pass morph.PathValues(ParamValues)`
		if p := recover(); p != want {
			t.Fatalf("panic %v, want %q", p, want)
		}
	}()
	morph.Handler(func(*http.Request, input) (bool, error) { return true, nil })
}

type item struct {
	State state    `json:"state"`
	Pair  [2]uint8 `json:"pair"`
}
type payload struct {
	ID      string    `path:"id"`
	Items   [][]*item `json:"items"`
	Values  [2]state  `json:"values"`
	Name    *string   `json:"name"`
	Enabled *bool     `json:"enabled,omitempty"`
	Amount  *int32    `json:"amount,omitempty"`
	Text    *string   `json:"text,omitempty"`
	From    int64     `json:"from,string"`
	To      *uint64   `json:"to,string,omitempty" morph:"bigint"`
	At      time.Time `json:"at" morph:"date"`
	Skip    string    `json:"-"`
}

const date = "2026-12-14T09:30:00.123456789+01:00"
const valid = `{"items":[[null,{"state":"draft","pair":[0,255]}]],"values":["a","b"],"name":null,"enabled":false,"amount":0,"text":"","from":"-9223372036854775808","to":"18446744073709551615","at":"` + date + `"}`

func TestJSON(t *testing.T) {
	calls := 0
	values := []string{"draft"}
	opt := morph.Enum("items.state", values...)
	values[0] = "changed"
	h := morph.ContextHandler(func(_ *morph.Context, in payload) (bool, error) {
		calls++
		if in.ID != "id" || in.Name != nil || in.From != math.MinInt64 || in.At.Format(time.RFC3339Nano) != date {
			t.Errorf("%+v", in)
		}
		if calls == 1 {
			if in.Items[0][0] != nil || *in.Items[0][1] != (item{"draft", [2]uint8{0, 255}}) || *in.Enabled || *in.Amount != 0 || *in.Text != "" || *in.To != math.MaxUint64 {
				t.Errorf("%+v", in)
			}
		} else if in.Enabled != nil || in.Amount != nil || in.Text != nil || in.To != nil || (in.Items == nil) != (calls == 2) {
			t.Errorf("%+v", in)
		}
		return true, nil
	}, opt, morph.Enum("values", "a", "b"))
	check(t, serve(h, "", "id", valid+" \n"), 200, "true")
	for _, items := range []string{"null", "[]"} {
		check(t, serve(h, "", "id", fmt.Sprintf(`{"items":%s,"values":["b","a"],"name":null,"from":"-9223372036854775808","at":"%s"}`, items, date)), 200, "true")
	}
	for _, body := range []string{"", "null", "[]", "{}", "{", valid + "{}", valid + "!", valid + " null", valid[:len(valid)-1]} {
		check(t, serve(h, "", "id", body), 400, bad)
	}
	for old, replacements := range map[string][]string{
		`"items":`:               {`"Items":`, `"id":"id","items":`, `"Skip":"","items":`, `"items":null,"items":`},
		`"state":"draft"`:        {`"state":"bad"`, `"state":null`, `"STATE":"draft"`, `"x":0,"state":"draft"`, `"state":"draft","st\u0061te":"draft"`},
		`[0,255]`:                {`[0]`, `[0,0,0]`, `[0,256]`, `[null,1]`, `[0,1.0]`, `["0",1]`, `null`},
		`"b"`:                    {`"c"`, `1`},
		`"name":null,`:           {``, `"name":1,`},
		"false":                  {"null", `"false"`, "0"},
		`"amount":0`:             {`"amount":2147483648`, `"amount":null`},
		`"text":""`:              {`"text":"\ud800"`, "\"text\":\"\xff\""},
		`"-9223372036854775808"`: {`"-9223372036854775809"`, `"-0"`, `"01"`, `"1e2"`, "1", "null"},
		`"18446744073709551615"`: {`"18446744073709551616"`, `"-1"`, "null"},
		date:                     {"2026-02-29T00:00:00Z", "2026-01-01T1:00:00Z", "2026-01-01T12:00:00", "2026-01-01T00:00:00+24:00", "2026-01-01T00:00:00+00:60", "2026-01-01T00:00:00,1Z", "2026-01-01T00:00:00.1234567891Z"},
	} {
		for _, replacement := range replacements {
			body := strings.Replace(valid, old, replacement, 1)
			t.Run(old+" to "+replacement, func(t *testing.T) { check(t, serve(h, "", "id", body), 400, bad) })
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}

func TestOptionalBody(t *testing.T) {
	type input struct {
		State *state `json:"state,omitempty"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (input, error) { return in, nil }, morph.Enum("state", "ready"))
	for _, body := range []string{"{}", `{"state":"ready"}`} {
		check(t, serve(h, "", "", body), 200, body)
	}
	for _, body := range []string{"", `{"state":null}`, `{"state":"no"}`} {
		check(t, serve(h, "", "", body), 400, bad)
	}
}

func TestRoundTrip(t *testing.T) {
	type record struct {
		Amount float64    `json:"amount"`
		ID     uint64     `json:"id,string"`
		Tags   []string   `json:"tags"`
		At     *time.Time `json:"at"`
	}
	h := morph.Handler(func(_ *http.Request, in record) (record, error) { return in, nil })
	valid := `{"amount":1.25,"id":"18446744073709551615","tags":[],"at":"2026-12-14T09:30:00.123456789+01:00"}`
	check(t, serve(h, "", "", valid), 200, valid)
	// The server still reads a null list as nil, and sends a nil list as [].
	check(t, serve(h, "", "", `{"amount":0,"id":"0","tags":null,"at":null}`), 200, `{"amount":0,"id":"0","tags":[],"at":null}`)
	for _, body := range []string{`{"amount":1e400}`, `{"tags":{}}`, `{"tags":[`, `{"at":{}}`} {
		check(t, serve(h, "", "", body), 400, bad)
	}
}

func TestEmbeddedPathParams(t *testing.T) {
	type PathParams struct {
		Team string `path:"team"`
		ID   string `path:"id"`
	}
	type Input struct {
		PathParams
		Title  string `json:"title"`
		Active *bool  `query:"active"`
	}
	h := morph.Handler(func(r *http.Request, in Input) (string, error) {
		if in.Active == nil || *in.Active {
			t.Fatal("lost optional false")
		}
		return in.Team + "/" + in.ID + "/" + in.Title, nil
	})
	r := httptest.NewRequest("PATCH", "/?active=false", strings.NewReader(`{"title":"new"}`))
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("team", "a")
	r.SetPathValue("id", "p1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	check(t, w, 200, `"a/p1/new"`)
	check(t, serve(h, "active=false", "p1", `{"title":"new"}`), 400, bad)
}

type numbers struct {
	ID     int       `path:"id"`
	Page   *uint     `query:"page"`
	Scale  *float32  `query:"scale"`
	Int    int       `json:"int"`
	Uint   uint      `json:"uint"`
	Big    *int64    `json:"big,omitempty"`
	IDs    []int64   `json:"ids"`
	Pair   [2]uint64 `json:"pair"`
	Quoted int       `json:"quoted,string"`
	Ratio  float32   `json:"ratio"`
	Ratios []float32 `json:"ratios"`
}

// A JSON number holds a 64-bit integer only up to 2^53-1, the limit of JavaScript numbers.
// A float32 rejects a number that rounds to an infinite float32, as Math.fround does.
func TestNumbers(t *testing.T) {
	h := morph.Handler(func(_ *http.Request, in numbers) (numbers, error) { return in, nil })
	const max = `{"int":-9007199254740991,"uint":9007199254740991,"big":9007199254740991,"ids":[-9007199254740991,0],"pair":[0,9007199254740991],"quoted":"-9007199254740993","ratio":3.4028235e+38,"ratios":[-3.4028235e+38,1e-45]}`
	check(t, serve(h, "", "1", max), 200, `{"ID":1,"Page":null,"Scale":null,`+max[1:])
	check(t, serve(h, "page=9007199254740991&scale=-3.4028235e%2B38", "-9007199254740991", max), 200,
		`{"ID":-9007199254740991,"Page":9007199254740991,"Scale":-3.4028235e+38,`+max[1:])
	for old, replacements := range map[string][]string{
		`"int":-9007199254740991`:      {`"int":-9007199254740992`, `"int":9007199254740992`, `"int":-9223372036854775808`, `"int":1e3`, `"int":1.0`, `"int":"1"`},
		`"uint":9007199254740991`:      {`"uint":9007199254740992`, `"uint":-1`, `"uint":18446744073709551615`, `"uint":"1"`},
		`"big":9007199254740991`:       {`"big":9007199254740992`, `"big":9007199254740993`, `"big":"1"`},
		`"ids":[-9007199254740991`:     {`"ids":[-9007199254740992`, `"ids":["1"`},
		`"pair":[0,`:                   {`"pair":[-1,`, `"pair":[18446744073709551615,`},
		`"quoted":"-9007199254740993"`: {`"quoted":1`, `"quoted":"9223372036854775808"`, `"quoted":"1e3"`},
		// 2^128 - 2^103 is the tie between math.MaxFloat32 and infinity. It rounds to even, which is infinity.
		`"ratio":3.4028235e+38`:    {`"ratio":3.4028236e+38`, `"ratio":-3.4028236e+38`, `"ratio":340282356779733661637539395458142568448`, `"ratio":1e39`, `"ratio":1e400`, `"ratio":"1"`},
		`"ratios":[-3.4028235e+38`: {`"ratios":[-3.4028236e+38`},
	} {
		for _, replacement := range replacements {
			body := strings.Replace(max, old, replacement, 1)
			t.Run(replacement, func(t *testing.T) { check(t, serve(h, "", "1", body), 400, bad) })
		}
	}
	for _, query := range []string{"page=-1", "page=9007199254740992", "page=18446744073709551616", "scale=3.4028236e%2B38", "scale=1e39"} {
		check(t, serve(h, query, "1", max), 400, bad)
	}
	for _, id := range []string{"-9007199254740992", "9007199254740992", "9223372036854775808"} {
		check(t, serve(h, "", id, max), 400, bad)
	}

	// Go rounds the decimal text once to float32. Below the tie, it is math.MaxFloat32. JavaScript first
	// reads this text as the float64 tie itself, so Math.fround makes it infinite: the client is stricter.
	near := strings.Replace(max, "3.4028235e+38", "340282356779733661637539395458142568447", 1)
	w := serve(h, "", "1", near)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ratio":3.4028235e+38`) {
		t.Fatalf("got %d %s", w.Code, w.Body)
	}
}

// An optional list is nil when the key is missing and an empty slice for [], so a PATCH route can
// tell "not sent" from "clear". null is an error, as for an optional pointer.
func TestOptionalList(t *testing.T) {
	type note struct {
		Tags []state `json:"tags,omitempty"`
	}
	type input struct {
		Tags  []string `json:"tags,omitempty"`
		Notes []note   `json:"notes,omitempty"`
	}
	describe := func(list []string) string {
		if list == nil {
			return "nil"
		}
		return fmt.Sprintf("%q", list)
	}
	h := morph.Handler(func(_ *http.Request, in input) (string, error) {
		notes := "nil"
		if in.Notes != nil {
			notes = fmt.Sprint(len(in.Notes))
			for _, n := range in.Notes {
				notes += fmt.Sprintf(" %v", n.Tags == nil)
			}
		}
		return describe(in.Tags) + " " + notes, nil
	}, morph.Enum("notes.tags", "a"))
	for body, want := range map[string]string{
		`{}`:                                `"nil nil"`,
		`{"tags":[]}`:                       `"[] nil"`,
		`{"tags":["b","a",""]}`:             `"[\"b\" \"a\" \"\"] nil"`,
		`{"notes":[{},{"tags":["a"]}]}`:     `"nil 2 true false"`,
		`{"notes":[{"tags":[]}],"tags":[]}`: `"[] 1 false"`,
	} {
		check(t, serve(h, "", "", body), 200, want)
	}
	for _, body := range []string{`{"tags":null}`, `{"tags":[null]}`, `{"tags":"a"}`, `{"tags":[1]}`, `{"notes":null}`, `{"notes":[{"tags":null}]}`, `{"notes":[{"tags":["b"]}]}`} {
		check(t, serve(h, "", "", body), 400, bad)
	}
}

// A query list repeats its key once per item, in order. A missing key gives nil.
func TestQueryList(t *testing.T) {
	type input struct {
		Tags   []string  `query:"tag"`
		IDs    []int64   `query:"id"`
		States []state   `query:"state"`
		Ratios []float32 `query:"ratio"`
		Flag   *bool     `query:"flag"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (string, error) {
		return fmt.Sprintf("%q %v %q %v %v", in.Tags, in.IDs, in.States, in.Ratios, in.Tags == nil), nil
	}, morph.Enum("state", "a", "b"))
	for query, want := range map[string]string{
		"":                  `"[] [] [] [] true"`,
		"tag=b&tag=a&tag=b": `"[\"b\" \"a\" \"b\"] [] [] [] false"`,
		"tag=":              `"[\"\"] [] [] [] false"`,
		"id=-9007199254740991&id=0&id=9007199254740991": `"[] [-9007199254740991 0 9007199254740991] [] [] true"`,
		"state=b&state=a&ratio=1.5&ratio=2e-3":          `"[] [] [\"b\" \"a\"] [1.5 0.002] true"`,
	} {
		check(t, serve(h, query, "", ""), 200, want)
	}
	for _, query := range []string{"id=9007199254740992", "id=1&id=x", "id=1.0", "state=c", "tag=%ff", "ratio=1e39", "flag=true&flag=false", "Tag=a"} {
		check(t, serve(h, query, "", ""), 400, bad)
	}
}

type upper string

func (u upper) MarshalJSON() ([]byte, error) { return json.Marshal(strings.ToUpper(string(u))) }

// The result encoder has the semantics of encoding/json, except that a nil slice is [] at any
// depth. omitempty leaves out a nil or empty list, and omitzero leaves out only a nil list.
func TestResultEncoding(t *testing.T) {
	type item struct {
		Tags  []string `json:"tags"`
		Pairs [][]int  `json:"pairs"`
	}
	type result struct {
		Text     string     `json:"text"`
		ID       uint64     `json:"id,string"`
		At       time.Time  `json:"at"`
		Missing  *time.Time `json:"missing"`
		Name     upper      `json:"name"`
		Ratio    float64    `json:"ratio"`
		Items    []item     `json:"items"`
		Nil      []item     `json:"nil"`
		Empty    []string   `json:"empty,omitempty"`
		Kept     []string   `json:"kept,omitzero"`
		Absent   []string   `json:"absent,omitzero"`
		Optional *string    `json:"optional,omitempty"`
		Ignored  string     `json:"-"`
	}
	full := result{
		Text: "<a href=\"x\">&\u2028</a>", ID: math.MaxUint64, At: time.Date(2026, 12, 14, 9, 30, 0, 123, time.FixedZone("", 3600)),
		Name: "morph", Ratio: 1e21, Items: []item{{Tags: []string{"a"}, Pairs: [][]int{{1}}}}, Nil: []item{},
		Empty: []string{"x"}, Kept: []string{}, Absent: []string{"y"}, Ignored: "x",
	}
	for value, want := range map[*result]string{
		&full: "",
		{Items: []item{{Pairs: [][]int{nil}}}, Kept: []string{}}: `{"text":"","id":"0","at":"0001-01-01T00:00:00Z","missing":null,"name":"","ratio":0,"items":[{"tags":[],"pairs":[[]]}],"nil":[],"kept":[]}`,
	} {
		// Without nil slices, the bytes are the same as with encoding/json.
		legacy, err := json.Marshal(*value)
		if err != nil {
			t.Fatal(err)
		}
		h := morph.Handler(func(*http.Request, struct{}) (result, error) { return *value, nil })
		check(t, serve(h, "", "", ""), 200, cmp.Or(want, string(legacy)))
	}
	list := morph.Handler(func(*http.Request, struct{}) ([]string, error) { return nil, nil })
	check(t, serve(list, "", "", ""), 200, "[]")
}

// A result has no null for a nil map, list or []byte. A nil pointer and a nil RawMessage are null.
func TestNilResults(t *testing.T) {
	type result struct {
		Map   map[string][]int           `json:"map"`
		Maps  []map[string][]int         `json:"maps"`
		Bytes []byte                     `json:"bytes"`
		Raw   json.RawMessage            `json:"raw"`
		Next  *result                    `json:"next"`
		Maybe map[string]int             `json:"maybe,omitempty"`
		Kept  map[string]int             `json:"kept,omitzero"`
		Data  []byte                     `json:"data,omitzero"`
		JSON  json.RawMessage            `json:"json,omitempty"`
		Raws  map[string]json.RawMessage `json:"raws"`
	}
	const empty = `{"map":{},"maps":[],"bytes":"","raw":null,"next":null,"raws":{}}`
	serveResult := func(out *result) *httptest.ResponseRecorder {
		return serve(morph.Handler0(func(*http.Request) (*result, error) { return out, nil }), "", "", "")
	}
	check(t, serveResult(nil), 200, "null")
	check(t, serveResult(&result{}), 200, empty)
	check(t, serveResult(&result{
		Map: map[string][]int{"b": {1}, "a": nil}, Maps: []map[string][]int{nil}, Bytes: []byte{0xfb, 0xff}, Next: &result{},
		Kept: map[string]int{}, Data: []byte{}, JSON: json.RawMessage("null"), Raws: map[string]json.RawMessage{"x": nil},
	}), 200, `{"map":{"a":[],"b":[1]},"maps":[{}],"bytes":"+/8=","raw":null,"next":`+empty+`,"kept":{},"data":"","json":null,"raws":{"x":null}}`)
	check(t, serve(morph.Handler0(func(*http.Request) (map[string]int, error) { return nil, nil }), "", "", ""), 200, "{}")
	check(t, serve(morph.Handler0(func(*http.Request) ([]byte, error) { return nil, nil }), "", "", ""), 200, `""`)
	check(t, serve(morph.Handler0(func(*http.Request) (*uuid.UUID, error) { return nil, nil }), "", "", ""), 200, "null")
}

type audit struct {
	ID    string `json:"auditId"`
	State state  `json:"state"`
}
type Paging struct {
	audit
	ID     string `json:"pagingId"`
	Cursor *int   `query:"cursor"`
	States []state
}
type Named struct {
	Name string `json:"name"`
}

func (n Named) Validate() error {
	if n.Name == "" {
		return morph.Invalid("name", "Required")
	}
	return nil
}

// The wire fields of untagged embedded structs belong to the outer object, also when an outer field
// shadows their Go name. An embedded struct with a JSON name is a normal field.
func TestEmbedding(t *testing.T) {
	type params struct {
		ID string `path:"id"`
	}
	type input struct {
		params
		Paging
		ID    string `json:"ownId"`
		Named `json:"named"`
		*item
	}
	h := morph.Handler(func(_ *http.Request, in input) (string, error) {
		return fmt.Sprint(in.params.ID, in.Paging.audit.ID, in.Paging.State, in.Paging.ID, *in.Cursor, in.ID, in.Name), nil
	}, morph.Enum("state", "ok"))
	const body = `{"auditId":"a","state":"ok","pagingId":"b","ownId":"c","named":{"name":"d"}}`
	check(t, serve(h, "cursor=1", "p", body), 200, `"paokb1cd"`)
	for _, replacement := range []string{`"audit":{},"ownId"`, `"Paging":{},"ownId"`, `"States":[],"ownId"`, `"pair":[1,2],"ownId"`, `"ID":"","ownId"`} {
		check(t, serve(h, "cursor=1", "p", strings.Replace(body, `"ownId"`, replacement, 1)), 400, bad)
	}
	for _, missing := range []string{`"auditId":"a",`, `"pagingId":"b",`, `"ownId":"c",`, `,"named":{"name":"d"}`} {
		check(t, serve(h, "cursor=1", "p", strings.Replace(body, missing, "", 1)), 400, bad)
	}
	check(t, serve(h, "cursor=1", "p", strings.Replace(body, `"ok"`, `"no"`, 1)), 400, bad)
	check(t, serve(h, "cursor=x", "p", body), 400, bad)

	// encoding/json writes the same fields, so an echo of a pure JSON model has the same bytes.
	type model struct {
		audit
		Named
		ID string `json:"id"`
	}
	echo := morph.Handler(func(_ *http.Request, in model) (model, error) { return in, nil }, morph.Enum("state", "ok"))
	const flat = `{"auditId":"a","state":"ok","name":"n","id":"c"}`
	check(t, serve(echo, "", "", flat), 200, flat)
	// Go promotes the single Validate method.
	check(t, serve(echo, "", "", strings.Replace(flat, `"n"`, `""`, 1)), 422, `{"error":{"code":"VALIDATION_FAILED","message":"Required","field":"name"}}`)
}

const id1 = "f81d4fae-7dec-11d0-a765-00a0c91e6bf6"
const id2 = "00000000-0000-0000-0000-000000000002"

// A type with text methods is one string in every source, whatever its kind is.
func TestText(t *testing.T) {
	type input struct {
		ID     uuid.UUID            `path:"id"`
		After  *uuid.UUID           `query:"after"`
		IDs    []uuid.UUID          `query:"ids"`
		From   *net.IP              `query:"from"`
		Net    net.IP               `query:"net"`
		Big    *big.Int             `query:"big"`
		Owner  uuid.UUID            `json:"owner"`
		Parent *uuid.UUID           `json:"parent"`
		Editor *uuid.UUID           `json:"editor,omitempty"`
		Addr   netip.Addr           `json:"addr"`
		IP     net.IP               `json:"ip"`
		Pair   [2]uuid.UUID         `json:"pair"`
		Items  []uuid.UUID          `json:"items"`
		Map    map[uuid.UUID]net.IP `json:"map"`
	}
	calls := 0
	h := morph.Handler(func(_ *http.Request, in input) (input, error) {
		calls++
		if in.ID != uuid.MustParse(id1) || in.Net.String() != "10.0.0.1" {
			t.Errorf("%+v", in)
		}
		return in, nil
	})
	const body = `"owner":"` + id1 + `","parent":null,"addr":"::1","ip":"127.0.0.1","pair":["` + id1 + `","` + id2 + `"],"items":["` + id2 + `"],"map":{"` + id1 + `":"::1"}}`
	check(t, serve(h, "net=10.0.0.1", id1, "{"+body), 200,
		`{"ID":"`+id1+`","After":null,"IDs":[],"From":null,"Net":"10.0.0.1","Big":null,`+body)
	const extra = `"editor":"` + id2 + `",`
	want := `{"ID":"` + id1 + `","After":"` + id2 + `","IDs":["` + id1 + `","` + id2 + `"],"From":"::1","Net":"10.0.0.1","Big":123456789012345678901234567890,` +
		strings.Replace(body, `"addr"`, extra+`"addr"`, 1)
	full := "{" + extra + body
	check(t, serve(h, "net=10.0.0.1&after="+id2+"&ids="+id1+"&ids="+id2+"&from=::1&big=123456789012345678901234567890", id1, full), 200, want)
	for _, query := range []string{"", "net=x", "net=10.0.0.1&net=10.0.0.2", "net=10.0.0.1&after=", "net=10.0.0.1&after=null", "net=10.0.0.1&after=" + id1 + "&after=" + id1, "net=10.0.0.1&ids=" + id1 + "&ids=x", "net=10.0.0.1&from=1", "net=10.0.0.1&big=1.5", "net=10.0.0.1&big=%ff"} {
		check(t, serve(h, query, id1, "{"+body), 400, bad)
	}
	for _, path := range []string{"", "x", "..", id1 + "0"} {
		check(t, serve(h, "net=10.0.0.1", path, "{"+body), 400, bad)
	}
	for old, replacements := range map[string][]string{
		`"owner":"` + id1 + `"`: {`"owner":null`, `"owner":""`, `"owner":"x"`, `"owner":1`, `"owner":[1]`, `"owner":{}`, `"owner":true`},
		`"parent":null`:         {`"parent":""`, `"parent":[]`},
		`"editor":"` + id2:      {`"editor":null,"x":"`, `"editor":"x`},
		`"addr":"::1"`:          {`"addr":"::x"`, `"addr":null`},
		`"ip":"127.0.0.1"`:      {`"ip":null`, `"ip":[127,0,0,1]`, `"ip":"fwAAAQ=="`},
		`"pair":["`:             {`"pair":[null,"`, `"pair":["` + id1 + `","`},
		`"items":["`:            {`"items":[null,"`, `"items":["x`},
		`"::1"}}`:               {`null}}`, `"x"}}`, `[]}}`},
		`"map":{"`:              {`"map":{"x`, `"map":{"":"::1","`, `"map":{"` + strings.ToUpper(id1) + `":"::1","`, `"map":{"` + id1 + `":"::1","`},
	} {
		for _, replacement := range replacements {
			check(t, serve(h, "net=10.0.0.1", id1, strings.Replace(full, old, replacement, 1)), 400, bad)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}

type money struct{ cents int }

func (m money) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `"%d.%02d"`, m.cents/100, m.cents%100), nil
}

func (m *money) UnmarshalJSON(b []byte) error {
	var whole, cents int
	if _, err := fmt.Sscanf(string(b), `"%d.%02d"`, &whole, &cents); err != nil {
		return err
	}
	m.cents = whole*100 + cents
	return nil
}

type level int

func (l level) MarshalJSONTo(e *jsontext.Encoder) error {
	return e.WriteToken(jsontext.String(strings.Repeat("+", int(l))))
}

func (l *level) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	token, err := d.ReadToken()
	if err != nil {
		return err
	}
	if *l = level(len(token.String())); *l > 3 {
		return errors.New("too high")
	}
	return nil
}

// morph:"string" passes a JSON string, and nothing else, to the JSON methods of the type.
func TestCodecText(t *testing.T) {
	type input struct {
		Price money  `json:"price" morph:"string"`
		Old   *money `json:"old" morph:"string"`
		Sale  *money `json:"sale,omitempty" morph:"string"`
		Level level  `json:"level" morph:"string"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (input, error) { return in, nil })
	const body = `{"price":"12.05","old":null,"sale":"1.00","level":"++"}`
	check(t, serve(h, "", "", body), 200, body)
	const short = `{"price":"12.05","old":"0.01","level":""}`
	check(t, serve(h, "", "", short), 200, short)
	for old, replacements := range map[string][]string{
		`"12.05"`: {`"x"`, `""`, `null`, `12.05`, `{}`, `["12.05"]`, `true`, `"12.05`, "\"\xff\"", `"\ud800"`},
		`null`:    {`1`, `""`},
		`"1.00"`:  {`null`, `1`},
		`"++"`:    {`"++++"`, `2`, `null`, `[]`},
	} {
		for _, replacement := range replacements {
			check(t, serve(h, "", "", strings.Replace(body, old, replacement, 1)), 400, bad)
		}
	}
	// The JSON methods of big.Int use a number, so the type cannot read a JSON string.
	type number struct {
		N *big.Int `json:"n" morph:"string"`
	}
	n := morph.Handler(func(_ *http.Request, in number) (bool, error) { return in.N == nil, nil })
	check(t, serve(n, "", "", `{"n":null}`), 200, "true")
	for _, value := range []string{`"1"`, `1`, `"x"`, `""`, `[]`} {
		check(t, serve(n, "", "", `{"n":`+value+`}`), 400, bad)
	}
}

func TestMap(t *testing.T) {
	type Meta map[string]string
	type input struct {
		Meta    Meta                       `json:"meta"`
		Nested  map[string]map[string]item `json:"nested"`
		IDs     map[int64][]*item          `json:"ids"`
		Bytes   map[uint8][2]int           `json:"bytes"`
		States  map[state]state            `json:"states"`
		Deep    map[string]map[state]bool  `json:"deep"`
		Maybe   map[string]*int            `json:"maybe,omitempty"`
		Pointed []map[string]time.Time     `json:"pointed,omitzero"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (string, error) {
		return fmt.Sprintf("%v %v", in.Meta == nil, in.Maybe == nil), nil
	},
		morph.Enum("nested,value,value.state", "s"), morph.Enum("states,key", "k"), morph.Enum("states,value", "v"),
		morph.Enum("deep,value,key", "d"))
	echo := morph.Handler(func(_ *http.Request, in input) (input, error) { return in, nil },
		morph.Enum("states,key", "k"), morph.Enum("states,value", "v"))
	const body = `{"meta":{"":"","a b":"é"},"nested":{"x":{"y":{"state":"s","pair":[1,2]}},"z":{}},"ids":{"-9223372036854775808":[],"9223372036854775807":[null,{"state":"s","pair":[3,4]}]},` +
		`"bytes":{"255":[-1,1]},"states":{"k":"v"},"deep":{"x":{"d":true}},"maybe":{"n":null,"o":0},"pointed":[{"at":"2026-12-14T09:30:00Z"}]}`
	check(t, serve(h, "", "", body), 200, `"false false"`)
	check(t, serve(echo, "", "", body), 200, body)
	const empty = `{"meta":{},"nested":{},"ids":{},"bytes":{},"states":{},"deep":{}}`
	check(t, serve(h, "", "", empty), 200, `"false true"`)
	check(t, serve(h, "", "", strings.Replace(empty, `"deep"`, `"maybe":{},"deep"`, 1)), 200, `"false false"`)
	check(t, serve(h, "", "", strings.ReplaceAll(empty, "{}", "null")), 200, `"true true"`)
	for old, replacements := range map[string][]string{
		`"meta":{`:                   {`"meta":[`, `"meta":{"":"",`, `"meta":{"x":null,`, `"meta":{"x":1,`, `"meta":{"a\u0020b":"",`, `"meta":{"\ud800":"",`, `"meta":{1:"",`, `"meta":"",{`},
		`"meta":{"":"","a b":"é"}`:   {`"meta":[]`, `"meta":""`, `"meta":1`, `"meta":{`},
		`"y":{"state":"s"`:           {`"y":{"state":"x"`, `"y":{"x":1,"state":"s"`, `"y":{`, `"y":null,"q":{"state":"s"`},
		`"-9223372036854775808":`:    {`"-9223372036854775809":`, `"9223372036854775808":`, `"01":`, `"+1":`, `"-0":`, `"1.0":`, `"1e1":`, `"":`, `" 1":`, `"x":`, `"null":`},
		`"255":`:                     {`"256":`, `"-1":`, `"0255":`},
		`[-1,1]`:                     {`[1]`, `null`, `[1,1,1]`},
		`"k":`:                       {`"v":`, `"":`, `"k":"v","x":`},
		`"v"}`:                       {`"k"}`, `null}`},
		`"d":`:                       {`"e":`},
		`"maybe":{"n":null,"o":0}`:   {`"maybe":null`, `"maybe":{"n":""}`},
		`"at":"2026-12-14T09:30:00Z`: {`"at":"2026-12-14`},
	} {
		for _, replacement := range replacements {
			changed := strings.Replace(body, old, replacement, 1)
			if changed == body {
				t.Fatal(old)
			}
			t.Run(old+" to "+replacement, func(t *testing.T) { check(t, serve(h, "", "", changed), 400, bad) })
		}
	}
}

func TestBytes(t *testing.T) {
	type Blob []byte
	type input struct {
		Data  []byte            `json:"data"`
		Blob  Blob              `json:"blob"`
		Maybe []byte            `json:"maybe,omitempty" morph:"base64"`
		List  [][]byte          `json:"list"`
		Map   map[string][]byte `json:"map"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (string, error) {
		return fmt.Sprintf("%x %x %v %v %x %x", in.Data, in.Blob, in.Data == nil, in.Maybe == nil, in.List, in.Map), nil
	})
	const rest = `,"list":["","AA=="],"map":{"a":"AAA="}}`
	for value, want := range map[string]string{
		`"+/8=","blob":"AAEC"`:       `"fbff 000102 false true [ 00] map[61:0000]"`,
		`"","blob":"","maybe":""`:    `"  false false [ 00] map[61:0000]"`,
		`null,"blob":null`:           `"  true true [ 00] map[61:0000]"`,
		`"\u0041\u0041==","blob":""`: `"00  false true [ 00] map[61:0000]"`,
	} {
		check(t, serve(h, "", "", `{"data":`+value+rest), 200, want)
	}
	for _, value := range []string{
		`"AA"`, `"AA="`, `"AA==="`, `"AB=="`, `"AAB="`, `"A"`, `"-_8="`, `"AA==\n"`, `"A\nA=="`, `"\r\n"`, `" "`, `"AA== "`, `"AA==AA=="`, `"="`, `"é==="`,
		`[0]`, `[]`, `{}`, `1`, `true`,
	} {
		check(t, serve(h, "", "", `{"data":`+value+`,"blob":""`+rest), 400, bad)
		check(t, serve(h, "", "", `{"data":"","blob":`+value+rest), 400, bad)
		check(t, serve(h, "", "", `{"data":"","blob":"","maybe":`+value+rest), 400, bad)
	}
	check(t, serve(h, "", "", `{"data":"","blob":"","maybe":null`+rest), 400, bad)
}

// json.RawMessage keeps any valid JSON, and null is a value also in an optional field.
func TestRawMessage(t *testing.T) {
	type input struct {
		Raw   json.RawMessage            `json:"raw"`
		Maybe json.RawMessage            `json:"maybe,omitempty"`
		List  []json.RawMessage          `json:"list"`
		Map   map[string]json.RawMessage `json:"map"`
	}
	var kept input
	h := morph.Handler(func(_ *http.Request, in input) (bool, error) { kept = in; return true, nil })
	const big = `{"n":123456789012345678901234567890.10, "a":[1e999,"\u003c"]}`
	check(t, serve(h, "", "", `{"raw": `+big+` ,"maybe":null,"list":[null,{}],"map":{"a":null,"b":[1]}}`), 200, "true")
	first := kept
	check(t, serve(h, "", "", `{"raw":null,"list":[],"map":null}`), 200, "true")
	// The first message is a copy that later requests cannot change.
	if got := fmt.Sprintf("%s %s %s %s", first.Raw, first.Maybe, first.List, first.Map); got != big+` null [null {}] map[a:null b:[1]]` {
		t.Fatal(got)
	}
	if string(kept.Raw) != "null" || kept.Maybe != nil || kept.Map != nil {
		t.Fatalf("%q", kept)
	}
	for _, value := range []string{``, `{`, `[1,]`, `{"a":1,"a":2}`, "\"\xff\"", `"\ud800"`, `NaN`, `nul`, `01`, `]`, `'a'`} {
		check(t, serve(h, "", "", `{"raw":`+value+`,"list":[],"map":{}}`), 400, bad)
		check(t, serve(h, "", "", `{"raw":0,"list":[`+value+`,1],"map":{}}`), 400, bad)
	}
	check(t, serve(h, "", "", `{"maybe":0,"list":[],"map":{}}`), 400, bad)
}

type comment struct {
	State   state              `json:"state"`
	Replies []comment          `json:"replies,omitempty"`
	Best    *comment           `json:"best,omitempty"`
	ByName  map[state]*comment `json:"byName,omitempty"`
}
type tree []tree
type table map[state]table

// The generator emits the enums of a recursive model once, with the path of its first occurrence.
func TestRecursion(t *testing.T) {
	type input struct {
		Root  comment  `json:"root"`
		Other *comment `json:"other,omitempty"`
		Tree  tree     `json:"tree"`
		Table table    `json:"table"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (input, error) { return in, nil },
		morph.Enum("root.state", "a", "b"), morph.Enum("root.byName,key", "k"), morph.Enum("table,key", "t"))
	const body = `{"root":{"state":"a","replies":[{"state":"b","best":{"state":"a","byName":{"k":{"state":"b"}}}}]},"other":{"state":"a","replies":[{"state":"b"}]},"tree":[[],[[]]],"table":{"t":{"t":{"t":{}}}}}`
	check(t, serve(h, "", "", body), 200, body)
	for old, replacements := range map[string][]string{
		`"k":{"state":"b"}`:    {`"k":{"state":"c"}`, `"x":{"state":"b"}`, `"k":{}`, `"k":{"state":"b","best":null}`},
		`"best":{"state":"a"`:  {`"best":{"state":"c"`},
		`"other":{"state":"a"`: {`"other":{"state":"c"`},
		`"tree":[`:             {`"tree":[1,`, `"tree":[{},`},
		`"t":{"t":{}}`:         {`"t":{"x":{}}`, `"t":{"t":[]}`},
	} {
		for _, replacement := range replacements {
			t.Run(replacement, func(t *testing.T) {
				check(t, serve(h, "", "", strings.Replace(body, old, replacement, 1)), 400, bad)
			})
		}
	}
	// A recursive input itself is the first occurrence, so its path has no prefix.
	root := morph.Handler(func(_ *http.Request, in comment) (comment, error) { return in, nil }, morph.Enum("state", "a"), morph.Enum("byName,key", "k"))
	const nested = `{"state":"a","replies":[{"state":"a","byName":{"k":{"state":"a"}}}]}`
	check(t, serve(root, "", "", nested), 200, nested)
	check(t, serve(root, "", "", strings.Replace(nested, `"k":{"state":"a"`, `"k":{"state":"b"`, 1)), 400, bad)
}

// jsontext limits the depth to 10000, so a body of 1 MiB cannot exhaust the stack.
func TestDeepNesting(t *testing.T) {
	type input struct {
		Tree  tree            `json:"tree"`
		Table table           `json:"table"`
		Root  *comment        `json:"root"`
		Raw   json.RawMessage `json:"raw"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (input, error) { return in, nil })
	body := func(tree, table, root, raw string) string {
		return `{"tree":` + tree + `,"table":` + table + `,"root":` + root + `,"raw":` + raw + `}`
	}
	nest := func(open, middle, close string, n int) string {
		return strings.Repeat(open, n) + middle + strings.Repeat(close, n)
	}
	for _, depth := range []int{9999, 10000} {
		status := 200
		if depth == 10000 {
			status = 400
		}
		for name, b := range map[string]string{
			"slice":   body(nest("[", "", "]", depth), "{}", "null", "0"),
			"map":     body("[]", nest(`{"":`, "{}", "}", depth-1), "null", "0"),
			"pointer": body("[]", "{}", nest(`{"state":"","best":`, `{"state":""}`, "}", depth-1), "0"),
			"raw":     body("[]", "{}", "null", nest("[", "", "]", depth)),
		} {
			w := serve(h, "", "", b)
			if w.Code != status || status == 200 && w.Body.String() != b {
				t.Fatalf("%s: depth %d gives %d", name, depth, w.Code)
			}
		}
	}
	const limit = 1<<20 - 100
	for _, open := range []string{"[", `{"":`, `{"state":"","best":`, `{"replies":[`} {
		deep := strings.Repeat(open, limit/len(open))
		for _, b := range []string{body(deep, "", "", ""), `{"table":` + deep, `{"root":` + deep, `{"raw":` + deep, `{"x":` + deep, deep} {
			check(t, serve(h, "", "", b), 400, bad)
		}
	}
	check(t, serve(h, "", "", body("["+strings.Repeat("[],", limit/3)+"[]]", "{}", "null", "0")[:limit]), 400, bad)
}

// All requests of a handler share one schema, so they must only read it.
func TestConcurrentDecode(t *testing.T) {
	h := morph.Handler(func(_ *http.Request, in comment) (comment, error) { return in, nil }, morph.Enum("state", "a"), morph.Enum("byName,key", "k"))
	const body = `{"state":"a","replies":[{"state":"a","byName":{"k":{"state":"a"}}}]}`
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 50 {
				if w := serve(h, "", "", body); w.Code != 200 || w.Body.String() != body {
					t.Errorf("%d %s", w.Code, w.Body)
				}
				if w := serve(h, "", "", strings.Replace(body, `"k"`, `"x"`, 1)); w.Code != 400 {
					t.Errorf("%d %s", w.Code, w.Body)
				}
			}
		})
	}
	wg.Wait()
}
