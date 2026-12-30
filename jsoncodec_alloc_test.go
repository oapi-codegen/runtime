//go:build !race && goexperiment.jsonv2 && go1.27 && !go1.28

package runtime_test

import (
	"runtime"
	"strings"
	"testing"
	"time"

	rt "github.com/oapi-codegen/runtime"
	"github.com/oapi-codegen/runtime/types"
)

// These tests follow the build constraint of the code they cover, and are not
// run with the race detector, which makes a sync.Pool drop items on purpose.
// When that constraint is revisited for a newer Go, keep them.

// bytesPerCall is the fewest bytes per call that rounds of calls allocated. A
// garbage collection may empty the pool in one round and cost it a regrown
// buffer; a regression costs every round.
func bytesPerCall(t *testing.T, v any) uint64 {
	t.Helper()

	const (
		rounds = 7
		calls  = 20
	)

	// The first call grows the buffer, whatever the codec.
	if _, err := rt.JSONMarshal(v); err != nil {
		t.Fatal(err)
	}

	best := ^uint64(0)

	for range rounds {
		var before, after runtime.MemStats

		runtime.GC()
		runtime.ReadMemStats(&before)

		for range calls {
			if _, err := rt.JSONMarshal(v); err != nil {
				t.Fatal(err)
			}
		}

		runtime.ReadMemStats(&after)

		best = min(best, (after.TotalAlloc-before.TotalAlloc)/calls)
	}

	return best
}

// A document that holds five or more values with a MarshalJSON method which
// calls the codec used to be marshalled, on Go 1.27, into a buffer regrown from
// 64 bytes on every call: about twice the output allocated per call.
func TestJSONMarshalNestedAllocatesAboutTheOutput(t *testing.T) {
	doc := benchDoc{Text: strings.Repeat("x", 40_000)}
	for range 16 {
		doc.Dates = append(doc.Dates, types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
	}

	out, err := rt.JSONMarshal(doc)
	if err != nil {
		t.Fatal(err)
	}

	if got, limit := bytesPerCall(t, doc), uint64(len(out))*3/2; got > limit {
		t.Fatalf("%d bytes allocated per call for an output of %d bytes; want at most %d", got, len(out), limit)
	}
}

// An output above a small pool limit must not cost more than json.Marshal
// does: it is grown from empty on every call otherwise.
func TestJSONMarshalLargeOutputAllocatesAboutTheOutput(t *testing.T) {
	large := strings.Repeat("x", 2_000_000)

	if got, limit := bytesPerCall(t, large), uint64(len(large))*3/2; got > limit {
		t.Fatalf("%d bytes allocated per call for an output of %d bytes; want at most %d", got, len(large), limit)
	}
}
