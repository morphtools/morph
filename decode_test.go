package morph_test

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/morphtools/morph"
)

func serve(h http.Handler, query, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("PATCH", "/posts/p1?"+query, strings.NewReader(body))
	r.SetPathValue("id", path)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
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
	for _, body := range []string{
		`{"amount":1.25,"id":"18446744073709551615","tags":[],"at":"2026-12-14T09:30:00.123456789+01:00"}`,
		`{"amount":0,"id":"0","tags":null,"at":null}`,
	} {
		check(t, serve(h, "", "", body), 200, body)
	}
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
	r.SetPathValue("team", "a")
	r.SetPathValue("id", "p1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	check(t, w, 200, `"a/p1/new"`)
	check(t, serve(h, "active=false", "p1", `{"title":"new"}`), 400, bad)
}
