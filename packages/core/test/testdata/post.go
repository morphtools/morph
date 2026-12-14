// Feed the browser decoder actual encoding/json output.
package main

import (
	"encoding/json"
	"os"
	"time"
)

type post struct {
	ID        int64     `json:"id,string"`
	CreatedAt time.Time `json:"createdAt"`
	Tags      []string  `json:"tags"`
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
}
