package morph_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/morphtools/morph"
)

const crossOrigin = `{"error":{"code":"CROSS_ORIGIN_REQUEST","message":"Cross-origin request rejected"}}`

// browser sends a request to https://example.com with the given Sec-Fetch-Site
// and Origin headers. An empty value leaves the header out.
func browser(h http.Handler, method, site, origin, contentType, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://example.com/api/posts/p1", strings.NewReader(body))
	for name, value := range map[string]string{"Sec-Fetch-Site": site, "Origin": origin, "Content-Type": contentType} {
		if value != "" {
			r.Header.Set(name, value)
		}
	}
	r.SetPathValue("id", "p1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCrossOrigin(t *testing.T) {
	type remove struct {
		ID string `path:"id"`
	}
	calls := 0
	h := morph.Handler(func(_ *http.Request, in remove) (string, error) {
		calls++
		return in.ID, nil
	})
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		// Another site cannot call an operation without a body, so it cannot
		// call one with a body either.
		check(t, browser(h, method, "cross-site", "https://evil.example", "", ""), 403, crossOrigin)
		check(t, browser(h, method, "cross-site", "https://evil.example", "text/plain", "{}"), 403, crossOrigin)
		check(t, browser(h, method, "cross-site", "https://evil.example", "application/json", "{}"), 403, crossOrigin)
		// A subdomain of the same site is another origin.
		check(t, browser(h, method, "same-site", "https://app.example.com", "", ""), 403, crossOrigin)
		// A browser without Sec-Fetch-Site sends Origin, which must match Host.
		check(t, browser(h, method, "", "https://evil.example", "", ""), 403, crossOrigin)
		check(t, browser(h, method, "", "null", "", ""), 403, crossOrigin)
	}
	if calls != 0 {
		t.Fatalf("the operation ran %d times", calls)
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		check(t, browser(h, method, "same-origin", "https://example.com", "", ""), 200, `"p1"`)
		check(t, browser(h, method, "none", "", "", ""), 200, `"p1"`)
		check(t, browser(h, method, "", "https://example.com", "", ""), 200, `"p1"`)
		// Servers, curl and webhooks send neither header.
		check(t, browser(h, method, "", "", "", ""), 200, `"p1"`)
	}
	// GET, HEAD and OPTIONS are safe methods. They must not change state.
	for _, method := range []string{"GET", "HEAD", "OPTIONS"} {
		check(t, browser(h, method, "cross-site", "https://evil.example", "", ""), 200, `"p1"`)
	}
	if calls != 19 {
		t.Fatalf("the operation ran %d times, want 19", calls)
	}
	// The origin check runs before the body checks.
	check(t, browser(h, "POST", "same-origin", "https://example.com", "text/plain", "{}"), 415,
		`{"error":{"code":"UNSUPPORTED_MEDIA_TYPE","message":"Content-Type must be application/json"}}`)
}

func TestTrustOrigins(t *testing.T) {
	h := morph.Handler0(func(*http.Request) (bool, error) { return true, nil })
	app := morph.TrustOrigins(h, "https://app.example.com", "http://localhost:3001")
	for _, origin := range []string{"https://app.example.com", "http://localhost:3001"} {
		check(t, browser(app, "DELETE", "same-site", origin, "", ""), 200, "true")
		check(t, browser(app, "DELETE", "cross-site", origin, "", ""), 200, "true")
		check(t, browser(app, "DELETE", "", origin, "", ""), 200, "true")
	}
	for _, origin := range []string{"https://evil.example", "http://app.example.com", "https://app.example.com:8443", "https://app.example.com/", ""} {
		check(t, browser(app, "DELETE", "cross-site", origin, "", ""), 403, crossOrigin)
	}
	check(t, browser(app, "DELETE", "same-origin", "https://example.com", "", ""), 200, "true")

	// An inner TrustOrigins keeps the origins of an outer one.
	nested := morph.TrustOrigins(morph.TrustOrigins(h, "https://b.example"), "https://a.example")
	for _, origin := range []string{"https://a.example", "https://b.example"} {
		check(t, browser(nested, "POST", "cross-site", origin, "", ""), 200, "true")
	}
	check(t, browser(nested, "POST", "cross-site", "https://c.example", "", ""), 403, crossOrigin)

	all := morph.TrustOrigins(h, "*")
	check(t, browser(all, "POST", "cross-site", "https://evil.example", "", ""), 200, "true")
	check(t, browser(all, "POST", "", "null", "", ""), 200, "true")

	for _, origin := range []string{"", "app.example.com", "https://app.example.com/path", "https://app.example.com?x=1", "https://"} {
		t.Run(origin, func(t *testing.T) {
			defer func() {
				if p, _ := recover().(string); !strings.HasPrefix(p, "morph: TrustOrigins: invalid origin") {
					t.Fatalf("panic %q", p)
				}
			}()
			morph.TrustOrigins(h, origin)
		})
	}
}
