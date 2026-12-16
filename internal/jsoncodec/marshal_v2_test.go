//go:build goexperiment.jsonv2 && go1.27 && !go1.28

package jsoncodec

import (
	"bytes"
	"strings"
	"testing"
)

func TestOversizedBufferIsNotPooled(t *testing.T) {
	// The buffer grows to more than the output, which is above the limit.
	if _, err := marshalDefault(strings.Repeat("y", maxPooledCap)); err != nil {
		t.Fatal(err)
	}

	for range 64 {
		if c := bufPool.Get().(*bytes.Buffer).Cap(); c > maxPooledCap {
			t.Fatalf("a buffer of %d bytes came back from the pool; the limit is %d", c, maxPooledCap)
		}
	}
}

func TestLargeBufferBelowTheLimitIsPooled(t *testing.T) {
	size := maxPooledCap / 4

	// A pool may drop an item (the race detector does so on purpose), so ask until one comes back.
	for range 200 {
		if _, err := marshalDefault(strings.Repeat("y", size)); err != nil {
			t.Fatal(err)
		}

		b := bufPool.Get().(*bytes.Buffer)
		got := b.Cap()
		bufPool.Put(b)

		if got >= size {
			return
		}
	}

	t.Fatalf("the buffer of a %d byte output never came back from the pool", size)
}

func TestSmallBufferIsPooled(t *testing.T) {
	// A pool may drop an item (the race detector does so on purpose), so ask until one comes back.
	for range 200 {
		if _, err := marshalDefault(map[string]int{"a": 1}); err != nil {
			t.Fatal(err)
		}

		b := bufPool.Get().(*bytes.Buffer)
		reused := b.Cap() > 0
		bufPool.Put(b)

		if reused {
			return
		}
	}

	t.Fatal("the buffer of a small Marshal never came back from the pool")
}
