// Command benchmarks exercises a dedicated production Next server on loopback.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"
)

type workload struct {
	name       string
	body, want []byte
}

func workloads() []workload {
	values := make([]int, 256)
	rows := make([]map[string]any, 256)
	for i := range values {
		values[i] = i
		rows[i] = map[string]any{"id": i, "name": fmt.Sprintf("item-%d", i), "price": i * 17 % 1000}
	}
	body, _ := json.Marshal(map[string]any{"values": values})
	items, _ := json.Marshal(map[string]any{"items": rows})
	return []workload{
		{"ping", nil, []byte(`{"message":"pong"}`)},
		{"sum", body, []byte(`{"total":32640}`)},
		{"items", nil, items},
		{"primes", nil, []byte(`{"count":2262}`)},
	}
}

func workflows() []workload {
	return []workload{
		{"workflow?mode=db", nil, []byte(`{"values":[1]}`)},
		{"workflow?mode=serial", nil, []byte(`{"values":[1,2,3]}`)},
		{"workflow?mode=parallel", nil, []byte(`{"values":[1,2,3]}`)},
		{"workflow?mode=api", nil, []byte(`{"values":[1]}`)},
	}
}

type sample struct {
	Route                             string
	Language                          string
	Clients, Round, Requests          int
	Seconds, RPS, P50ms, P95ms, P99ms float64
}

var client = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     &http.Transport{MaxIdleConnsPerHost: 16, DisableCompression: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (w workload) request(url string) error {
	method := "GET"
	if w.body != nil {
		method = "POST"
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(w.body))
	if err != nil {
		return err
	}
	if w.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != 200 || !bytes.Equal(bytes.TrimSpace(data), w.want) {
		return fmt.Errorf("%s: unexpected HTTP %d or body %.120s", url, res.StatusCode, data)
	}
	return nil
}

func (w workload) measure(url string, clients int, duration time.Duration) sample {
	times := make([][]time.Duration, clients)
	var group sync.WaitGroup
	start := time.Now()
	for i := range clients {
		group.Go(func() {
			for time.Since(start) < duration {
				before := time.Now()
				if err := w.request(url); err != nil {
					log.Fatal(err)
				}
				times[i] = append(times[i], time.Since(before))
			}
		})
	}
	group.Wait()
	elapsed := time.Since(start).Seconds()
	all := slices.Concat(times...)
	slices.Sort(all)
	percentile := func(p int) float64 { return float64(all[(len(all)*p-1)/100]) / 1e6 }
	return sample{
		Route: w.name, Clients: clients, Requests: len(all),
		Seconds: elapsed, RPS: float64(len(all)) / elapsed,
		P50ms: percentile(50), P95ms: percentile(95), P99ms: percentile(99),
	}
}

func main() {
	port := flag.Int("port", 3210, "loopback Next port")
	check := flag.Bool("check", false, "verify responses without load")
	ioOnly := flag.Bool("io", false, "measure simulated I/O workflows")
	flag.Parse()
	base := fmt.Sprintf("http://127.0.0.1:%d/api/", *port)
	languages := []string{"golang", "typescript"}
	cases := workloads()
	if *check {
		cases = append(cases, workflows()...)
	} else if *ioOnly {
		cases = workflows()
	}
	for _, w := range cases {
		for _, lang := range languages {
			if err := w.request(base + lang + "/" + w.name); err != nil {
				log.Fatal(err)
			}
		}
	}
	log.Printf("All %d responses match", len(cases)*len(languages))
	if *check {
		return
	}
	report := struct {
		Date, Platform, Go, Node, Next, CPU string
		Samples                             []sample
	}{
		Date:     time.Now().UTC().Format(time.RFC3339),
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Go:       runtime.Version(), Node: os.Getenv("BENCH_NODE"),
		Next: os.Getenv("BENCH_NEXT"), CPU: os.Getenv("BENCH_CPU"),
	}
	for _, clients := range []int{1, 16} {
		for _, w := range cases {
			for round := 1; round <= 4; round++ {
				for _, lang := range languages {
					url := base + lang + "/" + w.name
					w.measure(url, clients, 300*time.Millisecond)
					s := w.measure(url, clients, 1500*time.Millisecond)
					s.Language = lang
					s.Round = round
					report.Samples = append(report.Samples, s)
					log.Printf("%s %d clients round %d %s %.0f req/s", w.name, clients, round, lang, s.RPS)
				}
				slices.Reverse(languages)
			}
		}
	}
	if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
		log.Fatal(err)
	}
}
