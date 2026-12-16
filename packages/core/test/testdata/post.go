// Feed the browser decoder actual encoding/json output.
package main

import (
	"encoding/json"
	"math"
	"os"
	"time"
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
	enc := json.NewEncoder(os.Stdout)
	for _, tags := range [][]string{nil, {}, {"go"}} {
		if err := enc.Encode(post{9007199254740993, created, tags}); err != nil {
			panic(err)
		}
	}
	// A safe integer, then one that JavaScript cannot hold exactly.
	for _, id := range []int64{1<<53 - 1, 1<<53 + 1} {
		if err := enc.Encode(numbers{id, []int64{-id}, math.MaxFloat32}); err != nil {
			panic(err)
		}
	}
}
