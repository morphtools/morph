package route

import (
	"net/http"
	"sync"
	"time"

	"github.com/morphtools/morph"
)

type WorkflowInput struct {
	Mode string `query:"mode"`
}

type WorkflowResult struct {
	Values []int32 `json:"values"`
}

// morph:GET
func workflow(_ *http.Request, in WorkflowInput) (WorkflowResult, error) {
	const query = 5 * time.Millisecond
	values := make([]int32, 3)
	read := func(i int, delay time.Duration) {
		time.Sleep(delay)
		values[i] = int32(i + 1)
	}
	switch in.Mode {
	case "db":
		read(0, query)
		values = values[:1]
	case "serial":
		for i := range values {
			read(i, query)
		}
	case "parallel":
		var group sync.WaitGroup
		for i := range values {
			group.Go(func() { read(i, query) })
		}
		group.Wait()
	case "api":
		read(0, 40*time.Millisecond)
		values = values[:1]
	default:
		return WorkflowResult{}, morph.Fail(400, "BAD_MODE", "Unknown workflow")
	}
	return WorkflowResult{values}, nil
}
