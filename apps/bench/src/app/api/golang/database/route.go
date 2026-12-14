package route

import (
	"net/http"

	"github.com/morphtools/morph"
	"github.com/morphtools/morph/apps/bench/internal/benchdb"
)

type databaseInput struct {
	Mode string `query:"mode"`
	ID   string `query:"id"`
}

// The two modes have different response shapes, which Morph cannot express in one generated binding.
var handler = morph.Handler(database)

func GET(w http.ResponseWriter, r *http.Request) {
	handler.ServeHTTP(w, r)
}

func database(r *http.Request, in databaseInput) (any, error) {
	result, err := benchdb.Query(r.Context(), in.Mode, in.ID)
	if err == benchdb.ErrInvalidInput {
		return nil, morph.Fail(http.StatusBadRequest, "INVALID_INPUT", "Invalid input")
	}
	return result, err
}
