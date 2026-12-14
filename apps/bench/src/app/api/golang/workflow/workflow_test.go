package route

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestWorkflowDelay(t *testing.T) {
	for mode, ms := range map[string]int{"db": 5, "serial": 15, "parallel": 5, "api": 40} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				if _, err := workflow(nil, WorkflowInput{Mode: mode}); err != nil {
					t.Fatal(err)
				}
				if elapsed := time.Since(start); elapsed != time.Duration(ms)*time.Millisecond {
					t.Fatalf("elapsed %v, want %dms", elapsed, ms)
				}
			})
		})
	}
}
