package route

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/morphtools/morph/apps/bench/internal/benchdb"
)

func GET(w http.ResponseWriter, r *http.Request) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(params) != 2 || len(params["mode"]) != 1 || len(params["id"]) != 1 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	result, err := benchdb.Query(r.Context(), params.Get("mode"), params.Get("id"))
	if err == benchdb.ErrInvalidInput {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	data, err := json.Marshal(result)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}
