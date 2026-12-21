package morph_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/morphtools/morph"
)

type change struct {
	Title string `json:"title"`
}

var validations int

func (in change) Validate() error {
	validations++
	switch in.Title {
	case "":
		return morph.Invalid("title", "Required")
	case "unknown":
		return morph.Invalid("Title", "private")
	case "error":
		return errors.New("private")
	}
	return nil
}

func TestValidationOrder(t *testing.T) {
	validations = 0
	calls := 0
	h := morph.Handler(func(r *http.Request, in change) (string, error) {
		calls++
		if r.Header.Get("Authorization") != "yes" {
			t.Error("wrong request")
		}
		return in.Title, nil
	})
	middleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			morph.WriteError(w, morph.Fail(401, "LOGIN", "Sign in"))
			return
		}
		h.ServeHTTP(w, r)
	})
	check(t, serve(middleware, "", "", "{"), 401, `{"error":{"code":"LOGIN","message":"Sign in"}}`)
	run := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("PATCH", "/", strings.NewReader(body))
		r.Header.Set("Authorization", "yes")
		r.Header.Set("Content-Type", "application/json")
		middleware.ServeHTTP(w, r)
		return w
	}
	for _, body := range []string{"{", "{}", `{"title":1}`, `{"title":null}`, `{"title":""} []`} {
		check(t, run(body), 400, bad)
	}
	if validations != 0 {
		t.Fatal(validations)
	}
	check(t, run(`{"title":""}`), 422, `{"error":{"code":"VALIDATION_FAILED","message":"Required","field":"title"}}`)
	logs := captureLog(t)
	check(t, run(`{"title":"unknown"}`), 500, internal)
	check(t, run(`{"title":"error"}`), 500, internal)
	if want := "morph: PATCH /: cannot send error \"VALIDATION_FAILED\" with status 422 and field \"Title\", sent 500\n"; logs.String() != want {
		t.Fatalf("log %q, want %q", logs, want)
	}
	if calls != 0 || validations != 3 {
		t.Fatal(calls, validations)
	}
	check(t, run(`{"title":"done"}`), 200, `"done"`)
	if calls != 1 || validations != 4 {
		t.Fatal(calls, validations)
	}
}

func TestNoInput(t *testing.T) {
	calls := 0
	h := morph.Handler0(func(r *http.Request) (string, error) { calls++; return r.Method, nil })
	check(t, serve(h, "", "", ""), 200, `"PATCH"`)
	check(t, serve(h, "x=1", "", ""), 400, bad)
	check(t, serve(h, "", "", "{}"), 400, bad)
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestLimit(t *testing.T) {
	h := morph.Handler(func(_ *http.Request, in change) (bool, error) { return true, nil })
	body := `{"title":"ok"}`
	body += strings.Repeat(" ", (1<<20)-len(body))
	check(t, serve(h, "", "", body), 200, "true")
	const tooLarge = `{"error":{"code":"PAYLOAD_TOO_LARGE","message":"Request body too large"}}`
	// Readers other than strings.Reader give an unknown length, so Morph
	// counts the bytes that it reads.
	stream := func(r io.Reader, length int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest("PATCH", "/", r)
		req.Header.Set("Content-Type", "application/json")
		req.ContentLength = length
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	check(t, stream(io.MultiReader(strings.NewReader(body)), -1), 200, "true")
	check(t, stream(io.MultiReader(strings.NewReader(body), iotest.ErrReader(errors.New("private"))), -1), 400, bad)
	check(t, serve(h, "", "", body+" "), 413, tooLarge)
	check(t, stream(io.MultiReader(strings.NewReader(body+" ")), -1), 413, tooLarge)
}

func TestPublicErrors(t *testing.T) {
	logs := captureLog(t)
	for _, err := range []error{nil, errors.New("private"), morph.Invalid("title", "private"), morph.Fail(200, "OK", "private"), morph.Fail(600, "X", "private"), morph.Fail(400, "", "private")} {
		w := httptest.NewRecorder()
		morph.WriteError(w, err)
		check(t, w, 500, internal)
	}
	// A middleware cannot send Invalid or a wrong Fail, so the log tells why it sent 500.
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if want := `morph: WriteError cannot send error "VALIDATION_FAILED" with status 422 and field "title", sent 500`; len(lines) != 4 || lines[0] != want {
		t.Fatalf("log %q", logs)
	}
	h := morph.Handler0(func(*http.Request) (string, error) {
		return "private", fmt.Errorf("private: %w", morph.Fail(501, "NOT_IMPLEMENTED", "Not implemented"))
	})
	check(t, serve(h, "", "", ""), 501, `{"error":{"code":"NOT_IMPLEMENTED","message":"Not implemented"}}`)
}

func TestContext(t *testing.T) {
	type key struct{}
	deadline := time.Now().Add(time.Hour)
	ctx, cancel := context.WithDeadline(context.WithValue(t.Context(), key{}, "identity"), deadline)
	defer cancel()
	r := httptest.NewRequestWithContext(ctx, "GET", "/rewritten", nil)
	r.Header.Set("X-Proxy", "edge")
	r.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	w := httptest.NewRecorder()
	w.Header().Set("X-Request", "keep")
	w.Header().Set("Vary", "Origin")
	h := morph.ContextHandler0(func(c *morph.Context) (string, error) {
		var propagated context.Context = c
		if d, ok := propagated.Deadline(); !ok || !d.Equal(deadline) || c.Value(key{}) != "identity" {
			t.Error("lost context")
		}
		if c.Request != r || c.Request.URL.Path != "/rewritten" || c.Header("x-proxy") != "edge" {
			t.Error("lost request")
		}
		if cookie, err := c.Cookie("session"); err != nil || cookie.Value != "abc" {
			t.Error("lost cookie")
		}
		cancel()
		if c.Err() != context.Canceled || c.Done() != ctx.Done() {
			t.Error("lost cancellation")
		}
		c.Status(201)
		c.SetHeader("Cache-Control", "private")
		c.SetHeader("cache-control", "no-store")
		c.SetHeader("Vary", "Cookie")
		c.SetCookie(&http.Cookie{Name: "a", Value: "1", HttpOnly: true})
		c.SetCookie(&http.Cookie{Name: "b", Value: "2"})
		if w.Header().Get("Cache-Control") != "" || w.Header().Get("Set-Cookie") != "" {
			t.Error("early response")
		}
		return "ok", nil
	})
	h.ServeHTTP(w, r)
	check(t, w, 201, `"ok"`)
	if w.Header().Get("X-Request") != "keep" || w.Header().Get("Cache-Control") != "no-store" || strings.Join(w.Header().Values("Vary"), "|") != "Cookie" || strings.Join(w.Header().Values("Set-Cookie"), "|") != "a=1; HttpOnly|b=2" {
		t.Fatal(w.Header())
	}
}

func TestDiscardResponse(t *testing.T) {
	type misuse struct {
		stage func(*morph.Context)
		log   string
	}
	cases := map[string]misuse{
		"operation":      {func(*morph.Context) {}, ""},
		"encoding":       {func(*morph.Context) {}, "cannot encode the result as JSON, sent 500: json: unsupported value: NaN"},
		"status":         {func(c *morph.Context) { c.Status(204); c.Status(200) }, "ctx.Status(204): only 200 and 201 are supported, sent 500"},
		"cookie":         {func(c *morph.Context) { c.SetCookie(nil) }, "ctx.SetCookie(nil), sent 500"},
		"invalid cookie": {func(c *morph.Context) { c.SetCookie(&http.Cookie{Name: "a b", Value: "1"}) }, `ctx.SetCookie("a b"): http: invalid Cookie.Name, sent 500`},
		"invalid name":   {func(c *morph.Context) { c.SetHeader("bad name", "value") }, `ctx.SetHeader("bad name"): invalid header name, sent 500`},
		"invalid value":  {func(c *morph.Context) { c.SetHeader("X-Test", "a\r\nb") }, `ctx.SetHeader("X-Test"): the value contains a control character, sent 500`},
		"first problem":  {func(c *morph.Context) { c.Status(299); c.SetCookie(nil) }, "ctx.Status(299): only 200 and 201 are supported, sent 500"},
		"Set-Cookie":     {func(c *morph.Context) { c.SetHeader("set-cookie", "private") }, `ctx.SetHeader("set-cookie"): use ctx.SetCookie, sent 500`},
	}
	for _, name := range []string{"content-TYPE", "Content-Length", "Content-Encoding", "TRANSFER-encoding", "Trailer", "Connection", "Keep-Alive", "Upgrade", "TE"} {
		cases[name] = misuse{func(c *morph.Context) { c.SetHeader(name, "private") }, fmt.Sprintf("ctx.SetHeader(%q): Morph sets this header, sent 500", name)}
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			logs := captureLog(t)
			h := morph.ContextHandler0(func(c *morph.Context) (float64, error) {
				c.Status(201)
				c.SetHeader("X-Test", "private")
				c.SetCookie(&http.Cookie{Name: "foo", Value: "private"})
				m.stage(c)
				switch name {
				case "operation":
					return 0, morph.Fail(403, "DENIED", "Denied")
				case "encoding":
					return math.NaN(), nil
				}
				return 0, nil
			})
			w := serve(h, "", "", "")
			if name == "operation" {
				check(t, w, 403, `{"error":{"code":"DENIED","message":"Denied"}}`)
			} else {
				check(t, w, 500, internal)
			}
			if len(w.Header()) != 1 {
				t.Fatal(w.Header())
			}
			want := ""
			if m.log != "" {
				want = "morph: PATCH /posts/p1: " + m.log + "\n"
			}
			if logs.String() != want || strings.Contains(logs.String(), "private") {
				t.Fatalf("log %q, want %q", logs, want)
			}
		})
	}
}

func TestIsolation(t *testing.T) {
	type input struct {
		ID string `path:"id"`
	}
	h := morph.ContextHandler(func(c *morph.Context, in input) (string, error) {
		c.SetHeader("X-ID", in.ID)
		return c.Request.PathValue("id"), nil
	})
	var group sync.WaitGroup
	for i := range 64 {
		group.Go(func() {
			id := strconv.Itoa(i)
			w := serve(h, "", id, "")
			if w.Code != 200 || w.Header().Get("X-ID") != id || w.Body.String() != strconv.Quote(id) {
				t.Errorf("request %s: %v %s", id, w.Header(), w.Body)
			}
		})
	}
	group.Wait()
}

type pointerCheck struct {
	Title string `json:"title"`
}

func (in *pointerCheck) Validate() error { return nil }

func TestPointerValidate(t *testing.T) {
	defer func() {
		want := "morph: morph_test.pointerCheck declares Validate on a pointer receiver; use a value receiver: func (in morph_test.pointerCheck) Validate() error"
		if p := recover(); p != want {
			t.Fatalf("panic %v, want %q", p, want)
		}
	}()
	morph.Handler(func(*http.Request, pointerCheck) (bool, error) { return true, nil })
}

func TestPanic(t *testing.T) {
	logs := captureLog(t)
	h := morph.Handler(func(_ *http.Request, in change) (string, error) {
		if in.Title == "abort" {
			panic(http.ErrAbortHandler)
		}
		panic("private " + in.Title)
	})
	middleware := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request", "keep")
		h.ServeHTTP(w, r)
	})
	w := serve(middleware, "", "", `{"title":"boom"}`)
	check(t, w, 500, internal)
	if w.Header().Get("X-Request") != "keep" {
		t.Fatal(w.Header())
	}
	if !strings.HasPrefix(logs.String(), "morph: PATCH /posts/p1: panic: private boom\ngoroutine ") || !strings.Contains(logs.String(), "morph_test.TestPanic") {
		t.Fatalf("log %q", logs)
	}
	// Text from the request cannot add lines to the log.
	logs.Reset()
	check(t, serve(middleware, "", "", `{"title":"x\nmorph: forged"}`), 500, internal)
	if !strings.HasPrefix(logs.String(), `morph: PATCH /posts/p1: panic: "private x\nmorph: forged"`+"\ngoroutine ") {
		t.Fatalf("log %q", logs)
	}
	// A panic in Validate is recovered the same way.
	logs.Reset()
	check(t, serve(morph.Handler(func(*http.Request, panicCheck) (bool, error) { return true, nil }), "", "", `{"title":"x"}`), 500, internal)
	if !strings.HasPrefix(logs.String(), "morph: PATCH /posts/p1: panic: validate\n") {
		t.Fatalf("log %q", logs)
	}
	// net/http aborts the response without a log for ErrAbortHandler.
	defer func() {
		if p := recover(); p != http.ErrAbortHandler {
			t.Fatalf("panic %v", p)
		}
	}()
	serve(h, "", "", `{"title":"abort"}`)
	t.Fatal("no panic")
}

type panicCheck struct {
	Title string `json:"title"`
}

func (panicCheck) Validate() error { panic("validate") }

func TestErrorStatus(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
		ok     bool
	}{
		{morph.Fail(404, "NOT_FOUND", "Not found"), 404, "NOT_FOUND", true},
		{fmt.Errorf("load: %w", morph.Fail(409, "CONFLICT", "Conflict")), 409, "CONFLICT", true},
		{errors.Join(errors.New("private"), morph.Invalid("title", "Required")), 422, "VALIDATION_FAILED", true},
		{errors.New("private"), 0, "", false},
		{morph.Fail(302, "FOUND", "Moved"), 0, "", false},
		{morph.Fail(400, "", "No code"), 0, "", false},
		{morph.Fail(400, "VALIDATION_FAILED", "Wrong status"), 0, "", false},
		{nil, 0, "", false},
	} {
		status, code, ok := morph.ErrorStatus(c.err)
		if status != c.status || code != c.code || ok != c.ok {
			t.Errorf("%v: got %d %q %v", c.err, status, code, ok)
		}
	}
}

// A test can call an operation directly with a Context literal.
func TestZeroContext(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	c := &morph.Context{Context: t.Context(), Request: r}
	c.SetHeader("X-Test", "1")
	c.SetCookie(&http.Cookie{Name: "a", Value: "1"})
	c.Status(201)
	var zero morph.Context
	zero.SetHeader("X-Test", "1")
	zero.SetCookie(&http.Cookie{Name: "a", Value: "1"})
	zero.Status(299)
	zero.SetHeader("Content-Type", "text/plain")
}

func TestFieldErrors(t *testing.T) {
	type input struct {
		ID    string `path:"id"`
		Limit *int32 `query:"limit"`
	}
	h := morph.Handler(func(_ *http.Request, in input) (bool, error) {
		if in.ID == "missing" {
			return false, morph.Invalid("id", "Unknown post")
		}
		if in.Limit != nil && *in.Limit < 1 {
			return false, fmt.Errorf("limit: %w", morph.Invalid("limit", "Must be positive"))
		}
		return true, nil
	})
	check(t, serve(h, "", "missing", ""), 422, `{"error":{"code":"VALIDATION_FAILED","message":"Unknown post","field":"id"}}`)
	check(t, serve(h, "limit=0", "p1", ""), 422, `{"error":{"code":"VALIDATION_FAILED","message":"Must be positive","field":"limit"}}`)
	check(t, serve(h, "limit=1", "p1", ""), 200, "true")
}

// sameText marshals every value to one text, so two map keys collide.
type sameText int

func (sameText) MarshalText() ([]byte, error) { return []byte("k"), nil }

func TestDuplicateResultNames(t *testing.T) {
	type base struct {
		ID string `json:"id"`
	}
	type embedded struct {
		base
		Name string `json:"name"`
	}
	type ordinary struct {
		A    []int            `json:"a"`
		M    map[string]int   `json:"m"`
		Nil  map[string]int   `json:"nil"`
		Raw  json.RawMessage  `json:"raw"`
		Sub  embedded         `json:"sub"`
		Opt  *embedded        `json:"opt,omitempty"`
		Rows []map[string]any `json:"rows"`
	}
	for name, tc := range map[string]struct {
		result any
		status int
		body   string
		log    string
	}{
		"colliding keys": {map[sameText]int{1: 1, 2: 2}, 500, internal, `cannot encode the result as JSON, sent 500: `},
		"nested keys":    {struct{ M map[sameText]int }{map[sameText]int{1: 1, 2: 2}}, 500, internal, `cannot encode the result as JSON, sent 500: `},
		"raw duplicate":  {json.RawMessage(`{"a":1,"a":2}`), 500, internal, `cannot encode the result as JSON, sent 500: `},
		"one key":        {map[sameText]int{1: 1}, 200, `{"k":1}`, ""},
		"ordinary": {ordinary{A: []int{1}, M: map[string]int{"b": 2, "a": 1}, Raw: json.RawMessage(`{"x":[1,2]}`), Sub: embedded{base{"i"}, "n"}, Rows: []map[string]any{{"z": 1}}},
			200, `{"a":[1],"m":{"a":1,"b":2},"nil":{},"raw":{"x":[1,2]},"sub":{"id":"i","name":"n"},"rows":[{"z":1}]}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			logs := captureLog(t)
			w := serve(morph.Handler0(func(*http.Request) (any, error) { return tc.result, nil }), "", "", "")
			check(t, w, tc.status, tc.body)
			got := logs.String()
			if tc.log == "" && got != "" || !strings.Contains(got, tc.log) || tc.log != "" && !strings.Contains(got, "duplicate object member name") {
				t.Fatalf("log %q", got)
			}
		})
	}
}
