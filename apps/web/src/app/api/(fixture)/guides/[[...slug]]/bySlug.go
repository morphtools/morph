package route

import (
	"net/http"
)

type BySlugInput struct {
	PathParams
}

type BySlugResult struct {
	Slug []string `json:"slug"`
}

// bySlug returns the segments of an optional catch-all, an empty list without segments.
// morph:GET
func bySlug(r *http.Request, in BySlugInput) (BySlugResult, error) {
	return BySlugResult{Slug: in.Slug}, nil
}
