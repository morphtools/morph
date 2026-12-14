package benchdb

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
	config.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeCacheStatement
	config.ConnConfig.StatementCacheCapacity = 2
	return pgxpool.NewWithConfig(context.Background(), config)
})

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

var ErrInvalidInput = errors.New("invalid input")

// Query validates the request and executes the same workload for both Go handlers.
func Query(ctx context.Context, mode, rawID string) (any, error) {
	id64, err := strconv.ParseInt(rawID, 10, 32)
	if err != nil || id64 < 1 || id64 > 90000 || strconv.FormatInt(id64, 10) != rawID ||
		(mode != "lookup" && mode != "mixed") {
		return nil, ErrInvalidInput
	}
	id := int32(id64)
	db, err := pool()
	if err != nil {
		return nil, err
	}
	if mode == "lookup" {
		var p product
		err := db.QueryRow(ctx, lookupSQL, id).Scan(&p.ID, &p.Price, &p.Name)
		return p, err
	}

	rows, err := db.Query(ctx, mixedSQL, id)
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
		if p.ID != id+int32(len(items)) || p.Price != p.ID%1000 || p.Name != "item-"+strconv.Itoa(int(p.ID)) {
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
