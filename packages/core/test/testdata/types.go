// Send a response with the types that have their own codec, then decode each argument as the body of
// a client request and send the decoded value back.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"uuid"

	"github.com/morphtools/morph"
)

type node struct {
	Name     string `json:"name"`
	Children []node `json:"children"`
	Next     *node  `json:"next,omitempty"`
}

type model struct {
	ID     uuid.UUID            `json:"id"`
	Counts map[int64]int32      `json:"counts"`
	Names  map[uuid.UUID]string `json:"names"`
	Data   []byte               `json:"data"`
	Text   []byte               `json:"text" morph:"base64"`
	Tree   node                 `json:"tree"`
	Raw    json.RawMessage      `json:"raw"`
	Note   json.RawMessage      `json:"note,omitempty"`
}

func main() {
	id := uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	send(model{})
	send(model{
		ID:     id,
		Counts: map[int64]int32{-1 << 63: 1, 7: -2},
		Names:  map[uuid.UUID]string{id: "a"},
		Data:   []byte{251, 255, 0},
		Text:   []byte("hi"),
		Tree:   node{Name: "a", Children: []node{{Name: "b"}}, Next: &node{Name: "c"}},
		Raw:    json.RawMessage(`{"__proto__":[1,null]}`),
		Note:   json.RawMessage("null"),
	})
	echo := morph.Handler(func(_ *http.Request, in model) (model, error) { return in, nil })
	for _, body := range os.Args[1:] {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		serve(echo, r)
	}
}

func send(value model) {
	serve(morph.Handler0(func(*http.Request) (model, error) { return value, nil }), httptest.NewRequest("GET", "/", nil))
}

func serve(h http.Handler, r *http.Request) {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	fmt.Println(strings.TrimSpace(w.Body.String()))
}
