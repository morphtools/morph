// Feed the browser decoder the actual output of Morph handlers.
package main

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/morphtools/morph"
)

type post struct {
	ID        int64     `json:"id,string"`
	CreatedAt time.Time `json:"createdAt"`
	Tags      []string  `json:"tags"`
}

type numbers struct {
	ID    int64   `json:"id"`
	IDs   []int64 `json:"ids"`
	Ratio float32 `json:"ratio"`
}

func main() {
	created, err := time.Parse(time.RFC3339Nano, "2026-12-14T10:30:00.123456789+01:00")
	if err != nil {
		panic(err)
	}
	for _, tags := range [][]string{nil, {}, {"go"}} {
		emit(post{9007199254740993, created, tags})
	}
	// A safe integer, then one that JavaScript cannot hold exactly.
	for _, id := range []int64{1<<53 - 1, 1<<53 + 1} {
		emit(numbers{id, []int64{-id}, math.MaxFloat32})
	}
}

func emit[T any](value T) {
	h := morph.Handler(func(*http.Request, struct{}) (T, error) { return value, nil })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	fmt.Println(strings.TrimSpace(w.Body.String()))
}
