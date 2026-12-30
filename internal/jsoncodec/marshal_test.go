package jsoncodec

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
)

type failing struct{}

func (failing) MarshalJSON() ([]byte, error) { return nil, errors.New("no way") }

type nesting struct{ N int }

// MarshalJSON calls back into the codec, as the types in runtime/types do.
func (n nesting) MarshalJSON() ([]byte, error) { return Marshal(map[string]int{"n": n.N}) }

type text struct {
	A string  `json:"a"`
	B *int    `json:"b,omitempty"`
	C []byte  `json:"c"`
	D float64 `json:"d"`
	E any     `json:"e"`
	F map[string]nesting
}

func TestDefaultMarshalIsJSONMarshal(t *testing.T) {
	Set(nil)

	one := 1
	tests := map[string]any{
		"nil":          nil,
		"string":       `<a href="x">&</a>` + "\u2028",
		"struct":       text{A: "x", B: &one, C: []byte("abc"), D: 1.5, E: []any{1, "2"}, F: map[string]nesting{"k": {N: 1}}},
		"empty slice":  []int{},
		"nil slice":    []int(nil),
		"nested":       []nesting{{1}, {2}, {3}, {4}, {5}, {6}},
		"large string": strings.Repeat("x", 1<<20),
		"channel":      make(chan int),
		"func":         func() {},
		"nan":          math.NaN(),
		"inf":          []float64{math.Inf(1)},
		"marshaler":    failing{},
		"nested error": map[string]any{"a": []any{failing{}}},
		"map key":      map[bool]int{true: 1},
		"duplicate":    struct{ A, B int }{1, 2},
		"invalid utf-8": "a\xffb",
	}

	for name, v := range tests {
		t.Run(name, func(t *testing.T) {
			want, wantErr := json.Marshal(v)
			got, gotErr := Marshal(v)

			if string(got) != string(want) {
				t.Errorf("output: got %.80q, want %.80q", got, want)
			}

			if (gotErr == nil) != (wantErr == nil) {
				t.Fatalf("error: got %v, want %v", gotErr, wantErr)
			}

			if wantErr == nil {
				return
			}

			if gotErr.Error() != wantErr.Error() {
				t.Errorf("error text: got %q, want %q", gotErr, wantErr)
			}

			var wu, gu *json.UnsupportedTypeError
			if errors.As(wantErr, &wu) != errors.As(gotErr, &gu) {
				t.Errorf("UnsupportedTypeError: got %v, want %v", errors.As(gotErr, &gu), errors.As(wantErr, &wu))
			}

			var wv, gv *json.UnsupportedValueError
			if errors.As(wantErr, &wv) != errors.As(gotErr, &gv) {
				t.Errorf("UnsupportedValueError: got %v, want %v", errors.As(gotErr, &gv), errors.As(wantErr, &wv))
			}

			var wm, gm *json.MarshalerError
			if errors.As(wantErr, &wm) != errors.As(gotErr, &gm) {
				t.Errorf("MarshalerError: got %v, want %v", errors.As(gotErr, &gm), errors.As(wantErr, &wm))
			}
		})
	}
}

// The result is the caller's: a later Marshal must not change it.
func TestDefaultMarshalResultIsNotReused(t *testing.T) {
	Set(nil)

	first, err := Marshal("first value")
	if err != nil {
		t.Fatal(err)
	}

	for range 100 {
		if _, err := Marshal("second value, of the same length"); err != nil {
			t.Fatal(err)
		}
	}

	if string(first) != `"first value"` {
		t.Fatalf("a later Marshal changed an earlier result: %s", first)
	}
}

func TestDefaultMarshalConcurrent(t *testing.T) {
	Set(nil)

	want, _ := json.Marshal([]nesting{{1}, {2}, {3}, {4}, {5}, {6}, {7}})

	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for range 200 {
				got, err := Marshal([]nesting{{1}, {2}, {3}, {4}, {5}, {6}, {7}})
				if err != nil || string(got) != string(want) {
					t.Errorf("got %s, %v; want %s", got, err, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// The expected bytes are written out, so that the comparison with json.Marshal
// above can't agree on a wrong answer: on Go 1.27 json.Marshal is itself
// encoding/json/v2's Marshal.
func TestDefaultMarshalOutputIsV1(t *testing.T) {
	Set(nil)

	tests := []struct {
		name string
		in   any
		want string
	}{
		{"html is escaped", "<a>&", `"\u003ca\u003e\u0026"`},
		{"line separators are escaped", "\u2028\u2029", `"\u2028\u2029"`},
		{"nil slice is null", []int(nil), `null`},
		{"nil map is null", map[string]int(nil), `null`},
		{"bytes are base64", []byte("abc"), `"YWJj"`},
		{"map keys are sorted", map[string]int{"b": 2, "a": 1}, `{"a":1,"b":2}`},
		{"no trailing newline", 1, `1`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Marshal(tt.in)
			if err != nil {
				t.Fatal(err)
			}

			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
