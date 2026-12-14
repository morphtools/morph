package route

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/morphtools/morph"
)

const lookupSQL = "SELECT id, price, name FROM bench_products WHERE id = $1"
const mixedSQL = "SELECT id, price, name FROM bench_products WHERE id >= $1 ORDER BY id LIMIT 64"

var pool = sync.OnceValues(func() (*pgxpool.Pool, error) {
	url := os.Getenv("MORPH_BENCH_DATABASE_URL")
	if url == "" {
		return nil, errors.New("missing MORPH_BENCH_DATABASE_URL")
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.MaxConns = 16
	return pgxpool.NewWithConfig(context.Background(), config)
})

type databaseInput struct {
	Mode string `query:"mode"`
	ID   int32  `query:"id"`
}

type product struct {
	ID    int32  `json:"id"`
	Price int32  `json:"price"`
	Name  string `json:"name"`
}

type item struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Total int32  `json:"total"`
}

type mixedResult struct {
	Items []item `json:"items"`
}

// The two modes have different response shapes, which Morph cannot express in one generated binding.
var handler = morph.Handler(database)

func GET(w http.ResponseWriter, r *http.Request) {
	handler.ServeHTTP(w, r)
}

func database(r *http.Request, in databaseInput) (any, error) {
	if in.ID < 1 || in.ID > 90000 || (in.Mode != "lookup" && in.Mode != "mixed") {
		return nil, morph.Fail(400, "INVALID_INPUT", "Invalid input")
	}
	db, err := pool()
	if err != nil {
		return nil, err
	}
	if in.Mode == "lookup" {
		var p product
		err := db.QueryRow(r.Context(), lookupSQL, in.ID).Scan(&p.ID, &p.Price, &p.Name)
		return p, err
	}

	rows, err := db.Query(r.Context(), mixedSQL, in.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]item, 0, 64)
	for rows.Next() {
		var p product
		if err := rows.Scan(&p.ID, &p.Price, &p.Name); err != nil {
			return nil, err
		}
		if p.ID != in.ID+int32(len(items)) || p.Price != p.ID%1000 || p.Name != "item-"+strconv.Itoa(int(p.ID)) {
			return nil, errors.New("invalid benchmark product")
		}
		items = append(items, item{p.ID, strings.ToUpper(p.Name), p.Price * 3})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(items) != 64 {
		return nil, errors.New("incomplete benchmark products")
	}
	return mixedResult{items}, nil
}
