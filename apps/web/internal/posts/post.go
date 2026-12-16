package posts

import "time"

// Post is shared by the read and write operations.
type Post struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Viewer    string    `json:"viewer"`
	Subtitle  *string   `json:"subtitle"`
	CreatedAt time.Time `json:"createdAt"`
	Views     int       `json:"views"`
	Score     float32   `json:"score"`
	Revisions []int64   `json:"revisions"`
}
