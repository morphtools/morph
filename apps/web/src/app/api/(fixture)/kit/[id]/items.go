package route

import (
	"net/http"
	"uuid"

	"github.com/morphtools/morph/apps/web/internal/kit"
)

// KnownID is the only ID that has items.
const KnownID = "0b1a2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"

type ItemsInput struct {
	ID uuid.UUID `path:"id"`
	kit.Paging
	Tags []uuid.UUID `query:"tag"`
}

// items lists the items of one ID and returns nil for an unknown ID.
// morph:GET
func items(r *http.Request, in ItemsInput) (*kit.Page[kit.Item], error) {
	if in.ID.String() != KnownID {
		return nil, nil
	}
	page := kit.Page[kit.Item]{Items: []kit.Item{}, Limit: 10}
	if in.Offset != nil {
		page.Offset = *in.Offset
	}
	if in.Limit != nil {
		page.Limit = *in.Limit
	}
	for i, tag := range in.Tags {
		page.Items = append(page.Items, kit.Item{ID: tag, Title: "tag " + string(rune('a'+i))})
	}
	return &page, nil
}
