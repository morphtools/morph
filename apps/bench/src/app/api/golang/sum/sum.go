package route

import "net/http"

type SumInput struct {
	Values []int32 `json:"values"`
}
type SumResult struct {
	Total float64 `json:"total"`
}

// morph:POST
func sum(_ *http.Request, in SumInput) (SumResult, error) {
	total := 0
	for _, v := range in.Values {
		total += int(v)
	}
	return SumResult{float64(total)}, nil
}
