package route

import "net/http"

type PrimesResult struct {
	Count int32 `json:"count"`
}

// morph:GET
func primes(_ *http.Request) (PrimesResult, error) {
	count := 0
	for n := 2; n <= 20000; n++ {
		prime := true
		for d := 2; d*d <= n; d++ {
			if n%d == 0 {
				prime = false
				break
			}
		}
		if prime {
			count++
		}
	}
	return PrimesResult{int32(count)}, nil
}
