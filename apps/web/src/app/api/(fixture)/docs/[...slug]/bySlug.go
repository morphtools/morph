package route

import (
	"net/http"
)

type BySlugInput struct {
	PathParams
	Lang *string `query:"lang"`
}

type BySlugResult struct {
	Slug   []string `json:"slug"`
	Joined string   `json:"joined"`
	Lang   *string  `json:"lang"`
}

// bySlug returns the segments of a required catch-all. Joined is r.PathValue,
// which cannot tell an encoded slash from the slash between segments.
// morph:GET
func bySlug(r *http.Request, in BySlugInput) (BySlugResult, error) {
	return BySlugResult{Slug: in.Slug, Joined: r.PathValue("slug"), Lang: in.Lang}, nil
}
