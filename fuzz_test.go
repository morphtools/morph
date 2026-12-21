package morph_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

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
	f.Add("id", "flag=true&count=1&ratio=1", "application/json", `{"size":9007199254740992,"scale":3.4028236e38,"numbers":[-1]}`)
	f.Add("id", "flag=true&count=1&ratio=1&owner="+id1+"&net=::1&net=10.0.0.1", "application/json", fuzzValid)
	f.Add("id", "flag=true&count=1&ratio=1&owner=x", "application/json", `{"bytes":"AB==","ints":{"01":null},"ids":{"":{}},"price":1,"raw":[}`)
	f.Add("id", "flag=true&count=1&ratio=1", "application/json", `{"tree":`+strings.Repeat("[", 10001))
	// The result is the input, so a value that decodes must also encode.
	h := morph.Handler(func(_ *http.Request, in fuzzInput) (fuzzInput, error) { return in, nil },
		morph.Enum("state", "ok"), morph.Enum("items.state", "draft"), morph.Enum("values", "a", "b"),
		morph.Enum("comment.state", "a"), morph.Enum("comment.byName,key", "k"), morph.Enum("states,key", "k"), morph.Enum("states,value", "v"))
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
	for query, body := range map[string]string{
		"flag=true&count=1&ratio=0.5":                                      valid,
		"flag=false&count=-128&ratio=-2.5e-2&state=ok":                     valid,
		"flag=true&count=1&ratio=1&owner=" + id1 + "&net=::1&net=10.0.0.1": fuzzValid,
	} {
		if w := send("id", query, "application/json", body); w.Code != 200 {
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

var fuzzValid = valid[:len(valid)-1] + `,"embeddedId":"e","ids":{"` + id1 + `":{"state":"","pair":[1,2]}},"ints":{"-9223372036854775808":{"a":null}},"states":{"k":"v"},` +
	`"bytes":"+/8=","blobs":{"a":["AA=="]},"raw":{"a":[null,1e999]},"price":"1.05","level":"++","addr":"::1",` +
	`"comment":{"state":"a","replies":[{"state":"a","byName":{"k":{"state":"a","best":{"state":"a"}}}}]},"tree":[[],[[]]],"table":{"a":{"b":{}}}}`

type fuzzEmbedded struct {
	EmbeddedID *string `json:"embeddedId,omitempty"`
}
type fuzzInput struct {
	fuzzEmbedded
	Owner *uuid.UUID `query:"owner"`
	Nets  []net.IP   `query:"net"`

	ByID    map[uuid.UUID]item          `json:"ids,omitempty"`
	Ints    map[int64]map[string]*int64 `json:"ints,omitempty"`
	States  map[state]state             `json:"states,omitempty"`
	Bytes   []byte                      `json:"bytes,omitzero"`
	Blobs   map[string][][]byte         `json:"blobs,omitempty"`
	Raw     json.RawMessage             `json:"raw,omitempty"`
	Price   *money                      `json:"price,omitempty" morph:"string"`
	Level   *level                      `json:"level,omitempty" morph:"string"`
	Addr    *netip.Addr                 `json:"addr,omitempty"`
	Comment *comment                    `json:"comment,omitempty"`
	Tree    tree                        `json:"tree,omitempty"`
	Table   map[string]table            `json:"table,omitempty"`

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
	IDs     []uint64  `json:"numbers,omitempty"`
}
