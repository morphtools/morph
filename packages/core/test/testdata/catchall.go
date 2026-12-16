// Decode client URLs with the Go runtime, as a Next.js route at /api/docs/[[...slug]].
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"

	"github.com/morphtools/morph"
)

// paramValues decodes each segment on its own, like the helper that Next.js generates.
func paramValues(r *http.Request, name string) []string {
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/docs/")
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

type input struct {
	Slug []string `path:"slug"`
}

func main() {
	h := morph.Handler(func(_ *http.Request, in input) ([]string, error) { return in.Slug, nil }, morph.PathValues(paramValues))
	for _, target := range os.Args[1:] {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", target, nil))
		fmt.Println(strings.TrimSpace(w.Body.String()))
	}
}
