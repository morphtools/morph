package route

import (
	"context"
	"net/http"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/morphtools/morph"
)

type viewerKey struct{}

// HEAD samples these counters without adding a read.
var reads, writes, waiting, canceled atomic.Int64

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if os.Getenv("MORPH_FIXTURE") != "1" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		session, err := r.Cookie("morph_session")
		if err != nil || (session.Value != "alice" && session.Value != "bob") {
			morph.WriteError(w, morph.Fail(401, "UNAUTHENTICATED", "Sign in required"))
			return
		}

		if r.Method == http.MethodHead {
			w.Header().Set("X-Reads", strconv.FormatInt(reads.Load(), 10))
			w.Header().Set("X-Writes", strconv.FormatInt(writes.Load(), 10))
			w.Header().Set("X-Waiting", strconv.FormatInt(waiting.Load(), 10))
			w.Header().Set("X-Canceled", strconv.FormatInt(canceled.Load(), 10))
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.Header.Get("X-Fixture-Proxy") == "rewritten" {
			w.Header().Set("X-Fixture-Destination", r.URL.RequestURI())
		}
		ctx := context.WithValue(r.Context(), viewerKey{}, session.Value)
		next.ServeHTTP(timedWriter{w, time.Now()}, r.WithContext(ctx))
	})
}

// Report handler time up to response commit, before sending response bytes.
type timedWriter struct {
	http.ResponseWriter
	start time.Time
}

func (w timedWriter) WriteHeader(status int) {
	elapsed := float64(time.Since(w.start)) / float64(time.Millisecond)
	w.Header().Set("Server-Timing", "go;dur="+strconv.FormatFloat(elapsed, 'f', 3, 64))
	w.ResponseWriter.WriteHeader(status)
}
