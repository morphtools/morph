package route

import (
	"net/http"
	"strings"
	"time"

	"github.com/morphtools/morph"
	"github.com/morphtools/morph/apps/web/internal/posts"
)

type RenameInput struct {
	ID    string `path:"id"`
	Title string `json:"title"`
}

func (in RenameInput) Validate() error {
	if strings.TrimSpace(in.Title) == "" {
		return morph.Invalid("title", "Enter a title")
	}
	return nil
}

// rename changes the title of a post owned by the viewer.
// morph:PATCH
func rename(ctx *morph.Context, in RenameInput) (posts.Post, error) {
	writes.Add(1)
	// Stage before the permission check to exercise rollback on failure.
	ctx.Status(http.StatusCreated)
	ctx.SetHeader("X-Fixture-Write", "saved")
	for _, name := range []string{"morph_saved", "morph_edited"} {
		ctx.SetCookie(&http.Cookie{Name: name, Value: "1", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	if in.ID == "encoding-error" {
		// time.Time.MarshalJSON rejects years outside the four-digit range.
		return posts.Post{CreatedAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}, nil
	}
	return post(ctx, in.ID, &in.Title)
}
