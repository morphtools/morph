package route

import (
	"context"
	"sync"
	"time"

	"github.com/morphtools/morph"
	"github.com/morphtools/morph/apps/web/internal/posts"
)

// This fixture runs in one Go process. Only titles survive across requests.
var titles = map[string]string{"p1": "First draft", "p2": "Second draft", "a +% 世界": "Encoded"}
var owners = map[string]string{"p1": "alice", "p2": "bob"}
var titlesMu sync.Mutex

func post(ctx context.Context, id string, title *string) (posts.Post, error) {
	viewer := ctx.Value(viewerKey{}).(string)
	titlesMu.Lock()
	defer titlesMu.Unlock()
	if _, ok := titles[id]; !ok {
		return posts.Post{}, morph.Fail(404, "POST_NOT_FOUND", "Post not found")
	}
	if title != nil {
		if owners[id] != viewer {
			return posts.Post{}, morph.Fail(403, "FORBIDDEN", "Cannot edit this post")
		}
		titles[id] = *title
	}
	return posts.Post{
		ID: id, Title: titles[id], Viewer: viewer,
		CreatedAt: time.Date(2026, 12, 14, 9, 30, 0, 123456789, time.UTC),
		// The largest integer that a JSON number carries exactly to JavaScript.
		Views: 1<<53 - 1, Score: 0.1, Revisions: []int64{1, 2},
	}, nil
}
