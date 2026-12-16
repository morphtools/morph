package morph_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/morphtools/morph"
)

// FuzzDecode sends arbitrary path, query, body and Content-Type values to a
// handler with every input source. The decoder must never panic, and every
// response must be a known status with a JSON body.
func FuzzDecode(f *testing.F) {
	f.Add("id", "flag=true&count=1&ratio=0.5", "application/json", valid)
	f.Add("a/b", "flag=false&count=-128&ratio=-2.5e-2&state=ok", "application/json; charset=utf-8", valid)
	f.Add("..", "", "text/plain", "{}")
	f.Add("%20", "flag=x&flag=y", "application/json", `{"items":[[{"state":"draft","pair":[0,256]}]]}`)
	f.Add("id", "ratio=1e-400", "application/json", `{"amount":1e400}`)
	f.Add("id", "flag=true&count=1&ratio=1", "", "")
	f.Add("id", "%zz", "application/json", "\xff")
	f.Add("id", "flag=true&count=1&ratio=1", "application/json", `{"at":"2026-02-29T00:00:00Z","name":null}`)
	f.Add("id", "flag=true&count=1&ratio=1", "application/json", `{"size":9007199254740992,"scale":3.4028236e38,"ids":[-1]}`)
	h := morph.Handler(func(_ *http.Request, in fuzzInput) (bool, error) { return true, nil },
		morph.Enum("state", "ok"), morph.Enum("items.state", "draft"), morph.Enum("values", "a", "b"))
	send := func(path, query, contentType, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("PATCH", "/", strings.NewReader(body))
		r.URL.RawQuery = query
		r.Header.Set("Content-Type", contentType)
		if p, err := url.PathUnescape(path); err == nil {
			r.SetPathValue("id", p)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	// The first seeds must reach the operation, so mutations start from valid input.
	for _, query := range []string{"flag=true&count=1&ratio=0.5", "flag=false&count=-128&ratio=-2.5e-2&state=ok"} {
		if w := send("id", query, "application/json", valid); w.Code != 200 {
			f.Fatalf("seed: %d %s", w.Code, w.Body)
		}
	}
	f.Fuzz(func(t *testing.T, path, query, contentType, body string) {
		w := send(path, query, contentType, body)
		switch w.Code {
		case 200, 400, 413, 415:
		default:
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		if !json.Valid(w.Body.Bytes()) || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("response %v %q", w.Header(), w.Body)
		}
	})
}

type fuzzInput struct {
	ID      string    `path:"id"`
	State   *state    `query:"state"`
	Flag    bool      `query:"flag"`
	Count   int8      `query:"count"`
	Ratio   float64   `query:"ratio"`
	Items   [][]*item `json:"items"`
	Values  [2]state  `json:"values"`
	Name    *string   `json:"name"`
	Enabled *bool     `json:"enabled,omitempty"`
	Amount  *int32    `json:"amount,omitempty"`
	Text    *string   `json:"text,omitempty"`
	From    int64     `json:"from,string"`
	To      *uint64   `json:"to,string,omitempty" morph:"bigint"`
	At      time.Time `json:"at" morph:"date"`
	Size    *int      `json:"size,omitempty"`
	Scale   *float32  `json:"scale,omitempty"`
	IDs     []uint64  `json:"ids,omitempty"`
}
