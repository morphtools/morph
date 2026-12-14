package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"testing"
)

func TestFixtures(t *testing.T) {
	const base = "http://127.0.0.1/api/golang/"
	lookup, mixed := fixtures(base, "lookup"), fixtures(base, "mixed")
	seen := make(map[int]bool)
	for i, r := range lookup {
		u, err := url.Parse(r.url)
		if err != nil {
			t.Fatal(err)
		}
		id, err := strconv.Atoi(u.Query().Get("id"))
		if err != nil || id < 1 || id > 90000 || seen[id] {
			t.Fatalf("invalid or duplicate ID at %s", r.url)
		}
		seen[id] = true
		if mixed[i].url != fmt.Sprintf("%sdatabase?mode=mixed&id=%d", base, id) {
			t.Fatalf("mismatched lookup and mixed IDs at %d", i)
		}
		var row struct {
			ID, Price int
			Name      string
		}
		if err := json.Unmarshal(r.want, &row); err != nil || row.ID != id || row.Price != id%1000 || row.Name != fmt.Sprintf("item-%d", id) {
			t.Fatalf("invalid lookup result for %d", id)
		}
		var result struct {
			Items []struct {
				ID, Total int
				Name      string
			}
		}
		if err := json.Unmarshal(mixed[i].want, &result); err != nil || len(result.Items) != 64 {
			t.Fatalf("invalid result for %d", id)
		}
		for offset, item := range result.Items {
			n := id + offset
			if item.ID != n || item.Total != 3*(n%1000) || item.Name != fmt.Sprintf("ITEM-%d", n) {
				t.Fatalf("invalid transformed item %d", n)
			}
		}
	}
	if len(seen) != 1024 {
		t.Fatalf("got %d distinct products", len(seen))
	}
}
