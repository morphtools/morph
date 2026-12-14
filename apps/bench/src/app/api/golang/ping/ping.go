package route

import "net/http"

type PingResult struct {
	Message string `json:"message"`
}

// morph:GET
func ping(_ *http.Request) (PingResult, error) {
	return PingResult{"pong"}, nil
}
