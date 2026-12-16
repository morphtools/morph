package route

import (
	"net/http"
)

type ByTopicInput struct {
	PathParams
}

type ByTopicResult struct {
	Topic string `json:"topic"`
}

// byTopic returns the segment of a guides URL with one segment. Next.js sends these URLs here
// and not to the optional catch-all next to this folder.
// morph:GET
func byTopic(r *http.Request, in ByTopicInput) (ByTopicResult, error) {
	return ByTopicResult{Topic: in.Topic}, nil
}
