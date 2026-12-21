// Package kit holds the types of the fixture routes for maps, bytes, raw JSON, recursion,
// text types, embedding and generics.
package kit

import (
	"encoding/json"
	"fmt"
	"uuid"
)

// morph:enum
type Status string

const (
	Open   Status = "open"
	Closed Status = "closed"
)

type Author struct {
	Name string `json:"name"`
}

// Audit is embedded by value, so its fields sit next to the others on the wire.
type Audit struct {
	CreatedBy string `json:"createdBy"`
}

// Comment contains itself through Replies, so it becomes one named recursive type.
type Comment struct {
	Text    string    `json:"text"`
	Replies []Comment `json:"replies"`
}

// Version has its own JSON methods, so a field of this type needs morph:"string".
type Version struct{ Major, Minor int }

func (v Version) MarshalJSON() ([]byte, error) {
	return json.Marshal(fmt.Sprintf("%d.%d", v.Major, v.Minor))
}

func (v *Version) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}
	_, err := fmt.Sscanf(text, "%d.%d", &v.Major, &v.Minor)
	return err
}

// Shape is both the input and the output of the echo route.
type Shape struct {
	Audit
	Counts   map[string]int64  `json:"counts"`
	ByStatus map[Status]int    `json:"byStatus"`
	Authors  map[string]Author `json:"authors"`
	Blob     []byte            `json:"blob"`
	Token    []byte            `json:"token" morph:"base64"`
	Raw      json.RawMessage   `json:"raw"`
	Extra    json.RawMessage   `json:"extra,omitempty"`
	Thread   Comment           `json:"thread"`
	ID       uuid.UUID         `json:"id"`
	Parent   *uuid.UUID        `json:"parent"`
	Version  Version           `json:"version" morph:"string"`
}

type Item struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

type Page[T any] struct {
	Items  []T `json:"items"`
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
}

// Paging is embedded in the input of the items route.
type Paging struct {
	Offset *int `query:"offset"`
	Limit  *int `query:"limit"`
}
