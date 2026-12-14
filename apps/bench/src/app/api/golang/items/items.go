package route

import (
	"net/http"
	"strconv"
)

type Item struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Price int32  `json:"price"`
}
type ItemsResult struct {
	Items []Item `json:"items"`
}

// morph:GET
func items(_ *http.Request) (ItemsResult, error) {
	rows := make([]Item, 256)
	for i := range rows {
		rows[i] = Item{int32(i), "item-" + strconv.Itoa(i), int32(i * 17 % 1000)}
	}
	return ItemsResult{rows}, nil
}
