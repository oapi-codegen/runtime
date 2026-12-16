package runtime_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/oapi-codegen/runtime"
	"github.com/oapi-codegen/runtime/types"
)

type benchDoc struct {
	Text  string       `json:"text"`
	Dates []types.Date `json:"dates"`
}

// Each types.Date calls the codec from its MarshalJSON. On Go 1.27 with the
// default codec encoding through json.Marshal, a document of this size was
// marshalled into a buffer that was regrown from 64 bytes on every call once
// it held five or more such values.
func BenchmarkJSONMarshalNested(b *testing.B) {
	for _, n := range []int{0, 4, 5, 16} {
		doc := benchDoc{Text: strings.Repeat("x", 40_000)}
		for range n {
			doc.Dates = append(doc.Dates, types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
		}

		b.Run(fmt.Sprintf("dates=%d", n), func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, err := runtime.JSONMarshal(doc); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkJSONMarshalSmall(b *testing.B) {
	v := map[string]any{"id": 1, "name": "x", "date": types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}}

	b.ReportAllocs()

	for b.Loop() {
		if _, err := runtime.JSONMarshal(v); err != nil {
			b.Fatal(err)
		}
	}
}

// The streaming path: a response body is written with the codec's MarshalWrite,
// and the values in it call back into Marshal.
func BenchmarkJSONMarshalWriteNested(b *testing.B) {
	doc := benchDoc{Text: strings.Repeat("x", 40_000)}
	for range 16 {
		doc.Dates = append(doc.Dates, types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
	}

	b.ReportAllocs()

	for b.Loop() {
		if err := runtime.JSONMarshalWrite(io.Discard, doc); err != nil {
			b.Fatal(err)
		}
	}
}
