// Command load sends a fixed arrival rate or a fixed number of concurrent requests.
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
	"slices"
	"sync"
	"time"
)

type request struct {
	url  string
	want []byte
}

func fixtures(base, route string) []request {
	if route == "primes" {
		return []request{{base + "primes", []byte(`{"count":2262}`)}}
	}
	if route != "lookup" && route != "mixed" {
		log.Fatal("unknown route")
	}
	cases := make([]request, 1024)
	for i := range cases {
		id := 1 + (i*7919)%90000
		url := fmt.Sprintf("%sdatabase?mode=%s&id=%d", base, route, id)
		var buf bytes.Buffer
		if route == "lookup" {
			fmt.Fprintf(&buf, `{"id":%d,"price":%d,"name":"item-%d"}`, id, id%1000, id)
		} else {
			buf.WriteString(`{"items":[`)
			for n := id; n < id+64; n++ {
				if n != id {
					buf.WriteByte(',')
				}
				fmt.Fprintf(&buf, `{"id":%d,"name":"ITEM-%d","total":%d}`, n, n, (n%1000)*3)
			}
			buf.WriteString("]}")
		}
		cases[i] = request{url, buf.Bytes()}
	}
	return cases
}

func newClient() *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		Transport:     &http.Transport{MaxIdleConnsPerHost: 1100, DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

var scheduled = newClient()

func (r request) check(client *http.Client) {
	res, err := client.Get(r.url)
	if err != nil {
		log.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		log.Fatal(err)
	}
	if res.StatusCode != 200 || !bytes.Equal(bytes.TrimSpace(body), r.want) {
		log.Fatalf("%s HTTP %d got %.180s want %.180s", r.url, res.StatusCode, body, r.want)
	}
}

type result struct {
	Requests                          int
	Seconds, RPS, P50ms, P95ms, P99ms float64
}

func measure(cases []request, workers []*http.Client, rate int, duration time.Duration) result {
	var group sync.WaitGroup
	var times [][]time.Duration
	start := time.Now()
	if rate > 0 {
		// Schedule arrivals independently of completion. Include scheduler lag in latency.
		times = make([][]time.Duration, 1)
		times[0] = make([]time.Duration, int(duration.Seconds()*float64(rate)))
		for i := range times[0] {
			due := start.Add(time.Duration(i) * time.Second / time.Duration(rate))
			time.Sleep(time.Until(due))
			group.Go(func() {
				cases[i%len(cases)].check(scheduled)
				times[0][i] = time.Since(due)
			})
		}
		time.Sleep(time.Until(start.Add(duration)))
	} else {
		times = make([][]time.Duration, len(workers))
		for i, client := range workers {
			group.Go(func() {
				for j := i; time.Since(start) < duration; j++ {
					before := time.Now()
					cases[j%len(cases)].check(client)
					times[i] = append(times[i], time.Since(before))
				}
			})
		}
	}
	group.Wait()
	elapsed := time.Since(start).Seconds()
	values := slices.Concat(times...)
	slices.Sort(values)
	percentile := func(n int) float64 { return float64(values[(len(values)*n-1)/100]) / 1e6 }
	return result{len(values), elapsed, float64(len(values)) / elapsed, percentile(50), percentile(95), percentile(99)}
}

func main() {
	port := flag.Int("port", 0, "Next port")
	lang := flag.String("lang", "", "golang, plain or typescript")
	route := flag.String("route", "", "lookup, mixed or primes")
	clients := flag.Int("clients", 0, "concurrent workers")
	rate := flag.Int("rate", 0, "scheduled requests per second")
	seconds := flag.Int("seconds", 3, "measurement duration")
	windows := flag.Int("windows", 1, "consecutive measurements")
	check := flag.Bool("check", false, "verify both database modes for all handlers")
	warmup := flag.Int("warmup", 5, "warm-up seconds")
	flag.Parse()
	if *check {
		for _, language := range []string{"golang", "plain", "typescript"} {
			for _, mode := range []string{"lookup", "mixed"} {
				cases := fixtures(fmt.Sprintf("http://127.0.0.1:%d/api/%s/", *port, language), mode)
				cases[0].check(scheduled)
				cases[1].check(scheduled)
				log.Printf("%s %s OK", language, mode)
			}
		}
		return
	}
	if *warmup < 1 || *clients < 0 || *rate < 0 || (*clients > 0) == (*rate > 0) || *seconds < 1 || *windows < 1 {
		log.Fatal("select one positive rate or client count and positive duration")
	}
	cases := fixtures(fmt.Sprintf("http://127.0.0.1:%d/api/%s/", *port, *lang), *route)
	cases[0].check(scheduled)
	// Establish one reusable connection per worker in small batches before timing.
	workers := make([]*http.Client, *clients)
	var warm sync.WaitGroup
	for i := range workers {
		workers[i] = newClient()
		warm.Go(func() { cases[i%len(cases)].check(workers[i]) })
		if (i+1)%24 == 0 {
			warm.Wait()
		}
	}
	warm.Wait()
	measure(cases, workers, *rate, time.Duration(*warmup)*time.Second)
	fmt.Println("ready")
	if _, err := io.ReadFull(os.Stdin, make([]byte, 1)); err != nil {
		log.Fatal(err)
	}
	for range *windows {
		if err := json.NewEncoder(os.Stdout).Encode(measure(cases, workers, *rate, time.Duration(*seconds)*time.Second)); err != nil {
			log.Fatal(err)
		}
	}
}
