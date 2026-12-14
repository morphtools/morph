package morph_test

import (
	"context"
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
	check(t, run(`{"title":"unknown"}`), 500, internal)
	check(t, run(`{"title":"error"}`), 500, internal)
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
	r := httptest.NewRequest("PATCH", "/", io.MultiReader(strings.NewReader(body), iotest.ErrReader(errors.New("private"))))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	check(t, w, 400, bad)
	check(t, serve(h, "", "", body+" "), 413, `{"error":{"code":"PAYLOAD_TOO_LARGE","message":"Request body too large"}}`)
}

func TestPublicErrors(t *testing.T) {
	for _, err := range []error{nil, errors.New("private"), morph.Invalid("title", "private"), morph.Fail(200, "OK", "private"), morph.Fail(600, "X", "private"), morph.Fail(400, "", "private")} {
		w := httptest.NewRecorder()
		morph.WriteError(w, err)
		check(t, w, 500, internal)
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
		c.SetCookie(&http.Cookie{Name: "a", Value: "1", HttpOnly: true})
		c.SetCookie(&http.Cookie{Name: "b", Value: "2"})
		if w.Header().Get("Cache-Control") != "" || w.Header().Get("Set-Cookie") != "" {
			t.Error("early response")
		}
		return "ok", nil
	})
	h.ServeHTTP(w, r)
	check(t, w, 201, `"ok"`)
	if w.Header().Get("X-Request") != "keep" || w.Header().Get("Cache-Control") != "no-store" || strings.Join(w.Header().Values("Set-Cookie"), "|") != "a=1; HttpOnly|b=2" {
		t.Fatal(w.Header())
	}
}

func TestDiscardResponse(t *testing.T) {
	cases := map[string]func(*morph.Context){
		"operation":     func(*morph.Context) {},
		"encoding":      func(*morph.Context) {},
		"status":        func(c *morph.Context) { c.Status(204); c.Status(200) },
		"cookie":        func(c *morph.Context) { c.SetCookie(nil) },
		"invalid name":  func(c *morph.Context) { c.SetHeader("bad name", "value") },
		"invalid value": func(c *morph.Context) { c.SetHeader("X-Test", "a\r\nb") },
	}
	for _, name := range []string{"content-TYPE", "Content-Length", "TRANSFER-encoding", "Set-Cookie", "Trailer", "Connection", "Content-Encoding"} {
		cases[name] = func(c *morph.Context) { c.SetHeader(name, "private") }
	}
	for name, stage := range cases {
		t.Run(name, func(t *testing.T) {
			h := morph.ContextHandler0(func(c *morph.Context) (float64, error) {
				c.Status(201)
				c.SetHeader("X-Test", "private")
				c.SetCookie(&http.Cookie{Name: "foo", Value: "private"})
				stage(c)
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
