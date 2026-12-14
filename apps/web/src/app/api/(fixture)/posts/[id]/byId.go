package route

import (
	"errors"
	"net/http"
	"time"

	"github.com/morphtools/morph/apps/web/internal/posts"
)

type ByIDInput struct {
	ID   string `path:"id"`
	Wait *bool  `query:"wait"`
}

// byId reads a post for the authenticated viewer.
// morph:GET
func byId(r *http.Request, in ByIDInput) (posts.Post, error) {
	reads.Add(1)
	if in.Wait != nil && *in.Wait {
		waiting.Add(1)
		defer waiting.Add(-1)
		select {
		case <-r.Context().Done():
			canceled.Add(1)
			return posts.Post{}, r.Context().Err()
		case <-time.After(10 * time.Second):
			return posts.Post{}, errors.New("fixture cancellation timeout")
		}
	}
	if in.ID == "failure" {
		return posts.Post{}, errors.New("private fixture detail")
	}
	return post(r.Context(), in.ID, nil)
}
