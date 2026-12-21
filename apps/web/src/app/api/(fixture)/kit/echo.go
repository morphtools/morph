package route

import (
	"net/http"

	"github.com/morphtools/morph/apps/web/internal/kit"
)

// echo returns its input.
// morph:POST
func echo(r *http.Request, in kit.Shape) (kit.Shape, error) {
	return in, nil
}
