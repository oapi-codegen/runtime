package runtime

import (
	"encoding/json"
	"math"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oapi-codegen/nullable"
	"github.com/oapi-codegen/runtime/types"
)

type InnerArrayObject struct {
	Names []string `json:"names"`
}

type InnerObject struct {
	Name string
	ID   int
}

type InnerObject2 struct {
	Foo string
	Is  bool
}

type InnerObject3 struct {
	Foo   string
	Count *int `json:"count,omitempty"`
}

// These are all possible field types, mandatory and optional.
type AllFields struct {
	I    int              `json:"i"`
	Oi   *int             `json:"oi,omitempty"`
	Ab   *[]bool          `json:"ab,omitempty"`
	F    float32          `json:"f"`
	Of   *float32         `json:"of,omitempty"`
	B    bool             `json:"b"`
	Ob   *bool            `json:"ob,omitempty"`
	As   []string         `json:"as"`
	Oas  *[]string        `json:"oas,omitempty"`
	O    InnerObject      `json:"o"`
	Ao   []InnerObject2   `json:"ao"`
	Aop  *[]InnerObject3  `json:"aop"`
	Onas InnerArrayObject `json:"onas"`
	Oo   *InnerObject     `json:"oo,omitempty"`
	D    MockBinder       `json:"d"`
	Od   *MockBinder      `json:"od,omitempty"`
	M    map[string]int   `json:"m"`
	Om   *map[string]int  `json:"om,omitempty"`
}

func TestDeepObject(t *testing.T) {
	oi := int(5)
	of := float32(3.7)
	ob := true
	oas := []string{"foo", "bar"}
	oo := InnerObject{
		Name: "Marcin Romaszewicz",
		ID:   123,
	}
	om := map[string]int{
		"additional": 1,
	}

	d := MockBinder{Time: time.Date(2020, 2, 1, 0, 0, 0, 0, time.UTC)}

	two := 2

	srcObj := AllFields{
		I:   12,
		Oi:  &oi,
		F:   4.2,
		Of:  &of,
		B:   true,
		Ob:  &ob,
		Ab:  &[]bool{true},
		As:  []string{"hello", "world"},
		Oas: &oas,
		O: InnerObject{
			Name: "Joe Schmoe",
			ID:   456,
		},
		Ao: []InnerObject2{
			{Foo: "bar", Is: true},
			{Foo: "baz"},
		},
		Aop: &[]InnerObject3{
			{Foo: "a"},
			{Foo: "b", Count: &two},
		},
		Onas: InnerArrayObject{
			Names: []string{"Bill", "Frank"},
		},
		Oo: &oo,
		D:  d,
		Od: &d,
		M:  om,
		Om: &om,
	}

	marshaled, err := MarshalDeepObject(srcObj, "p")
	require.NoError(t, err)
	// Spaces in values are encoded as '+' per url.QueryEscape (form-encoded
	// convention, matching the pre-v2.7.0 behavior of url.Values.Encode()).
	require.EqualValues(t, "p[ab][0]=true&p[ao][0][Foo]=bar&p[ao][0][Is]=true&p[ao][1][Foo]=baz&p[ao][1][Is]=false&p[aop][0][Foo]=a&p[aop][1][Foo]=b&p[aop][1][count]=2&p[as][0]=hello&p[as][1]=world&p[b]=true&p[d]=2020-02-01&p[f]=4.2&p[i]=12&p[m][additional]=1&p[o][ID]=456&p[o][Name]=Joe%20Schmoe&p[oas][0]=foo&p[oas][1]=bar&p[ob]=true&p[od]=2020-02-01&p[of]=3.7&p[oi]=5&p[om][additional]=1&p[onas][names][0]=Bill&p[onas][names][1]=Frank&p[oo][ID]=123&p[oo][Name]=Marcin%20Romaszewicz", marshaled)

	// Use url.ParseQuery for the round-trip — it decodes percent-escapes and
	// '+' back to literal characters, matching what a real HTTP server does.
	params, err := url.ParseQuery(marshaled)
	require.NoError(t, err)

	var dstObj AllFields
	err = UnmarshalDeepObject(&dstObj, "p", params)
	require.NoError(t, err)
	assert.EqualValues(t, srcObj, dstObj)
}

// Item represents an item object for testing array of objects
type Item struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func TestDeepObject_TimeFields(t *testing.T) {
	type TimeObject struct {
		Created time.Time `json:"created"`
	}

	t.Run("RFC3339 time parses correctly", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[created]", "2024-01-15T10:30:00Z")

		var dst TimeObject
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC), dst.Created)
	})

	t.Run("date-only string parses correctly as time.Time", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[created]", "2024-01-15")

		var dst TimeObject
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), dst.Created)
	})

	t.Run("invalid time string returns error", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[created]", "not-a-time")

		var dst TimeObject
		err := UnmarshalDeepObject(&dst, "p", params)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "error parsing")
	})
}

func TestDeepObject_ArrayOfObjects(t *testing.T) {
	// Test case for:
	// name: items
	// style: deepObject
	// required: false
	// explode: true
	// schema:
	//   type: array
	//   minItems: 1
	//   items:
	//     type: object

	srcArray := []Item{
		{Name: "first", Value: "value1"},
		{Name: "second", Value: "value2"},
	}

	// Marshal the array to deepObject format
	marshaled, err := MarshalDeepObject(srcArray, "items")
	require.NoError(t, err)
	t.Log("Marshaled:", marshaled)

	// Expected format for array of objects with explode:true should be:
	// items[0][name]=first&items[0][value]=value1&items[1][name]=second&items[1][value]=value2

	// Parse the marshaled string into url.Values
	params := make(url.Values)
	marshaledParts := strings.Split(marshaled, "&")
	for _, p := range marshaledParts {
		parts := strings.Split(p, "=")
		require.Equal(t, 2, len(parts))
		params.Set(parts[0], parts[1])
	}

	// Unmarshal back to the destination array
	var dstArray []Item
	err = UnmarshalDeepObject(&dstArray, "items", params)
	require.NoError(t, err)

	// Verify the result matches the source
	assert.EqualValues(t, srcArray, dstArray)
	assert.Len(t, dstArray, 2)
	assert.Equal(t, "first", dstArray[0].Name)
	assert.Equal(t, "value1", dstArray[0].Value)
	assert.Equal(t, "second", dstArray[1].Name)
	assert.Equal(t, "value2", dstArray[1].Value)
}

func TestDeepObject_NonIndexedArray(t *testing.T) {
	t.Run("primitive string array", func(t *testing.T) {
		params := url.Values{}
		params.Add("p[vals]", "a")
		params.Add("p[vals]", "b")

		type Obj struct {
			Vals []string `json:"vals"`
		}

		var dst Obj
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "b"}, dst.Vals)
	})

	t.Run("object with mixed scalar and non-indexed array", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[op]", "eq")
		params.Add("p[vals]", "a")
		params.Add("p[vals]", "b")

		type Filter struct {
			Op   string   `json:"op"`
			Vals []string `json:"vals"`
		}

		var dst Filter
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, "eq", dst.Op)
		assert.Equal(t, []string{"a", "b"}, dst.Vals)
	})

	t.Run("key given once is an array of one element", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[names]", "a")
		params.Set("p[ids]", "1")
		params.Set("p[tags]", "b")

		type Filter struct {
			Names []string  `json:"names"`
			IDs   []int     `json:"ids"`
			Tags  *[]string `json:"tags"`
		}

		var dst Filter
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, []string{"a"}, dst.Names)
		assert.Equal(t, []int{1}, dst.IDs)
		require.NotNil(t, dst.Tags)
		assert.Equal(t, []string{"b"}, *dst.Tags)
	})

	t.Run("null and empty values are not elements", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[names]", "null")
		params.Set("p[ids]", "")

		type Filter struct {
			Names []string `json:"names"`
			IDs   []int    `json:"ids"`
		}

		var dst Filter
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Empty(t, dst.Names)
		assert.Empty(t, dst.IDs)
	})

	// Released versions write a nil slice in a field without omitempty as
	// p[vals]=null (https://github.com/oapi-codegen/runtime/issues/226), so
	// that has to keep reading as an array with no elements. The literal form
	// is covered above; this is the round trip.
	t.Run("nil slice written by MarshalDeepObject reads as no elements", func(t *testing.T) {
		type Filter struct {
			Op   string   `json:"op"`
			Vals []string `json:"vals"`
		}

		wire, err := MarshalDeepObject(Filter{Op: "eq"}, "p")
		require.NoError(t, err)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var dst Filter
		err = UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, "eq", dst.Op)
		assert.Empty(t, dst.Vals)
	})

	// Only a key given once is read this way. With indices, which is what
	// MarshalDeepObject writes, and as one of several values, "null" and the
	// empty string are ordinary elements. The README describes this limit.
	t.Run("null and empty values are elements in the other forms", func(t *testing.T) {
		type Filter struct {
			Vals []string `json:"vals"`
		}

		for _, vals := range [][]string{{"null"}, {""}, {"null", ""}} {
			wire, err := MarshalDeepObject(Filter{Vals: vals}, "p")
			require.NoError(t, err)

			params, err := url.ParseQuery(wire)
			require.NoError(t, err)

			var dst Filter
			err = UnmarshalDeepObject(&dst, "p", params)
			require.NoError(t, err, wire)
			assert.Equal(t, vals, dst.Vals, wire)
		}

		for query, want := range map[string][]string{
			"p[vals]=null&p[vals]=null": {"null", "null"},
			"p[vals]=null&p[vals]=a":    {"null", "a"},
			"p[vals]=&p[vals]=":         {"", ""},
		} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Filter
			err = UnmarshalDeepObject(&dst, "p", params)
			require.NoError(t, err, query)
			assert.Equal(t, want, dst.Vals, query)
		}
	})

	t.Run("single value that does not fit the element type is an error", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[ids]", "abc")

		type Filter struct {
			IDs []int `json:"ids"`
		}

		var dst Filter
		err := UnmarshalDeepObject(&dst, "p", params)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "expected a valid int")
	})

	t.Run("single value for an array inside an array", func(t *testing.T) {
		type Grid struct {
			Rows [][]string `json:"rows"`
		}

		for query, want := range map[string][][]string{
			"p[rows][0]=a":                           {{"a"}},
			"p[rows][0]=a&p[rows][1]=b&p[rows][1]=c": {{"a"}, {"b", "c"}},
		} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Grid
			err = UnmarshalDeepObject(&dst, "p", params)
			require.NoError(t, err, query)
			assert.Equal(t, want, dst.Rows, query)
		}
	})

	// A []byte is a string in the API (format: byte), not an array, so a
	// single value must not become an array of one uint8. It is the base64
	// text of the bytes:
	// https://github.com/oapi-codegen/runtime/issues/225
	t.Run("byte slice is not an array of one element", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[data]", "YWJj")

		type Blob struct {
			Data []byte `json:"data"`
		}

		var dst Blob
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, []byte("abc"), dst.Data)
	})
}

// A key is either a value or the parent of subscripts, and a path is given
// once. Input that says both is an error whichever key is seen first: the
// query is a map, so each case runs enough times to meet both orders.
func TestDeepObject_ConflictingKeys(t *testing.T) {
	type Inner struct {
		A string `json:"a"`
	}
	type Filter struct {
		Name string                 `json:"name"`
		Vals []string               `json:"vals"`
		Sub  *Inner                 `json:"sub"`
		Tags map[string]string      `json:"tags"`
		Any  map[string]interface{} `json:"any"`
	}

	for query, wantErr := range map[string]string{
		"p[name]=x&p[name][b]=y":           "conflicting values for [name]",
		"p[sub]=x&p[sub][a]=y":             "conflicting values for [sub]",
		"p[tags][k]=v&p[tags][k][j]=w":     "conflicting values for [tags][k]",
		"p[any][a][b]=1&p[any][a]=2":       "conflicting values for [any][a]",
		"p[vals]=a&p[vals][1]=b":           "conflicting values for [vals]",
		"p[vals]=a&p[vals]=b&p[vals][0]=c": "conflicting values for [vals][0]",
		"p[name]=x&p[[name]]=y":            "conflicting values for [name]",
	} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			for i := 0; i < 50; i++ {
				var dst Filter
				err = UnmarshalDeepObject(&dst, "p", params)
				require.Error(t, err)
				assert.Contains(t, err.Error(), wantErr)
				assert.Equal(t, Filter{}, dst)
			}
		})
	}

	t.Run("separate keys still bind", func(t *testing.T) {
		params, err := url.ParseQuery("p[name]=x&p[sub][a]=y&p[tags][k]=v&p[vals][0]=a&p[vals][1]=b")
		require.NoError(t, err)

		var dst Filter
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, Filter{
			Name: "x",
			Vals: []string{"a", "b"},
			Sub:  &Inner{A: "y"},
			Tags: map[string]string{"k": "v"},
		}, dst)
	})
}

// A subscript is text. It is the key of a map keyed by a string type, and an
// error for a map keyed by anything else, such as the map[bool]T behind a
// nullable field.
func TestDeepObject_MapKeyTypes(t *testing.T) {
	type Label string
	type Obj struct {
		Named   map[Label]string `json:"named"`
		ByBool  map[bool]string  `json:"byBool"`
		ByInt   map[int]string   `json:"byInt"`
		Regular map[string]int   `json:"regular"`
	}

	t.Run("named string key", func(t *testing.T) {
		params, err := url.ParseQuery("p[named][a]=x&p[regular][b]=2")
		require.NoError(t, err)

		var dst Obj
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, map[Label]string{"a": "x"}, dst.Named)
		assert.Equal(t, map[string]int{"b": 2}, dst.Regular)
	})

	for _, query := range []string{"p[byBool][true]=x", "p[byInt][1]=x"} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Obj
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "unhandled map key type")
		})
	}
}

// An unexported field, such as the one that holds the raw value of a
// generated union type, cannot be named by the input.
func TestDeepObject_UnexportedField(t *testing.T) {
	type Choice struct {
		Kind  string `json:"kind"`
		union string
	}
	type Obj struct {
		Choice Choice `json:"choice"`
	}

	for _, query := range []string{"p[choice][union]=x", "p[choice][union][a]=x"} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Obj
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "field [union] is not present in destination object")
			assert.Empty(t, dst.Choice.union)
		})
	}

	t.Run("exported fields beside it still bind", func(t *testing.T) {
		params, err := url.ParseQuery("p[choice][kind]=a")
		require.NoError(t, err)

		var dst Obj
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, "a", dst.Choice.Kind)
	})
}

// A field tagged `json:"-"` is not part of the object, so a subscript cannot
// name it (issue #230). MarshalDeepObject already leaves such a field out.
func TestDeepObject_IgnoredField(t *testing.T) {
	type Inner struct {
		Kind     string `json:"kind"`
		Internal string `json:"-"`
	}
	type Obj struct {
		Name     string            `json:"name"`
		Internal string            `json:"-"`
		Extra    map[string]string `json:"-"`
		Inner    *Inner            `json:"inner,omitempty"`
	}

	for _, query := range []string{
		"p[name]=x&p[-]=y",
		"p[name]=x&p[-][a]=y",
		"p[name]=x&p[Internal]=y",
		"p[name]=x&p[Extra][a]=y",
	} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Obj
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "is not present in destination object")
			assert.Empty(t, dst.Internal)
			assert.Empty(t, dst.Extra)

			var bound Obj
			err = BindQueryParameterWithOptions("deepObject", true, true, "p", params, &bound, BindQueryParameterOptions{})
			require.Error(t, err)
			assert.Empty(t, bound.Internal)
			assert.Empty(t, bound.Extra)
		})
	}

	t.Run("nested", func(t *testing.T) {
		params, err := url.ParseQuery("p[inner][kind]=a&p[inner][-]=y")
		require.NoError(t, err)

		var dst Obj
		err = UnmarshalDeepObject(&dst, "p", params)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "field [-] is not present in destination object")
	})

	t.Run("round trip leaves the field unset", func(t *testing.T) {
		src := Obj{
			Name:     "x",
			Internal: "secret",
			Extra:    map[string]string{"a": "b"},
			Inner:    &Inner{Kind: "a", Internal: "secret"},
		}
		marshaled, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		params, err := url.ParseQuery(marshaled)
		require.NoError(t, err)

		var dst Obj
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, Obj{Name: "x", Inner: &Inner{Kind: "a"}}, dst)
	})

	// encoding/json names a field tagged `json:"-,"` "-", so it is a
	// property of the object and binds as before.
	t.Run("a field named - still binds", func(t *testing.T) {
		type Dash struct {
			Name string `json:"name"`
			Dash string `json:"-,"` //nolint:staticcheck // SA5008: "-," deliberately names the member "-"
		}
		src := Dash{Name: "x", Dash: "y"}
		marshaled, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[-]=y&p[name]=x", marshaled)
		params, err := url.ParseQuery(marshaled)
		require.NoError(t, err)

		var dst Dash
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, src, dst)
	})
}

// assertDeepObjectWireSafe asserts the marshaled deepObject output is safe to
// use on the wire and round-trips correctly. Three invariants:
//
//  1. Every byte is 7-bit ASCII. RFC 3986 requires non-ASCII bytes to be
//     percent-encoded; Go's net/url is lenient and won't surface the bug, so
//     we check the bytes directly.
//  2. The output survives a full URL round trip:
//     URL.RawQuery → URL.String() → url.Parse() → URL.Query()
//     This catches characters (notably '#') that ParseQuery accepts in
//     isolation but that break when the string is assigned to URL.RawQuery
//     and re-parsed as part of a full URL.
//  3. Re-parsed values + UnmarshalDeepObject reconstruct the original.
func assertDeepObjectWireSafe(t *testing.T, marshaled, paramName string, dst, src interface{}) {
	t.Helper()

	if i := strings.IndexFunc(marshaled, func(r rune) bool {
		return r > unicode.MaxASCII
	}); i >= 0 {
		t.Fatalf("non-ASCII rune at byte offset %d; deepObject output must be percent-encoded; raw=%q", i, marshaled)
	}

	u, err := url.Parse("http://example.test/path")
	require.NoError(t, err)
	u.RawQuery = marshaled
	roundtrippedURL := u.String()

	parsedURL, err := url.Parse(roundtrippedURL)
	require.NoError(t, err, "URL round-trip failed; raw=%q url=%q", marshaled, roundtrippedURL)
	require.Empty(t, parsedURL.Fragment,
		"unexpected URL fragment %q after round-trip — unescaped '#' leaked into RawQuery; raw=%q",
		parsedURL.Fragment, marshaled)

	parsedQuery := parsedURL.Query()
	for k := range parsedQuery {
		require.True(t, strings.HasPrefix(k, paramName+"["),
			"unexpected top-level key %q after URL round-trip; raw=%q", k, marshaled)
	}

	err = UnmarshalDeepObject(dst, paramName, parsedQuery)
	require.NoError(t, err, "unmarshal failed; raw=%q", marshaled)
	assert.Equal(t, src, reflect.ValueOf(dst).Elem().Interface(),
		"round-trip mismatch; raw=%q", marshaled)
}

// TestDeepObject_URLEncoding pins issue
// https://github.com/oapi-codegen/runtime/issues/131: the marshaller must
// percent-encode reserved characters and non-ASCII bytes in values, in map
// keys, and in the param name itself. Without this, an `&` in a value
// silently injects an extra query parameter and non-ASCII content produces
// invalid URIs that RFC3986-compliant servers reject with 400.
func TestDeepObject_URLEncoding(t *testing.T) {
	type Inner struct {
		Name string `json:"name"`
	}
	type Outer struct {
		Field string `json:"field"`
		Inner Inner  `json:"inner"`
	}

	// Adversarial value cases. Each case puts the bad string in Field, with a
	// safe constant value in Inner.Name so we can also detect injection (a
	// stray top-level "inner.name=safe" pair would prove the value escaped its
	// enclosing param).
	valueCases := []struct {
		name string
		val  string
	}{
		{"empty", ""},
		{"plain ascii", "Alex"},
		{"space", "a b c"},
		{"ampersand", "a&admin=true"},
		{"equals", "k=v"},
		{"question mark", "what?"},
		{"hash fragment", "before#after"},
		{"plus literal", "1+2=3"},
		{"semicolon", "a;b;c"},
		{"comma", "a,b,c"},
		{"slash", "a/b/c"},
		{"colon", "key:value"},
		{"at sign", "user@host"},
		{"percent literal", "100%"},
		{"square brackets", "[bracketed]"},
		{"curly braces", "{json}"},
		{"reserved kitchen sink", "&=?#+;,/:@!$'()*[]"},
		{"single quote", "it's"},
		{"double quote", `say "hi"`},
		{"backtick", "`code`"},
		{"backslash", `a\b`},
		{"tab", "a\tb"},
		{"newline", "a\nb"},
		{"carriage return", "a\rb"},
		{"null byte", "a\x00b"},
		{"cjk hiragana", "こんにちは"},
		{"cjk han", "你好世界"},
		{"cyrillic", "Привет"},
		{"arabic", "مرحبا"},
		{"hebrew", "שלום"},
		{"thai", "สวัสดี"},
		{"emoji 4-byte", "🚀"},
		{"emoji zwj sequence", "👨‍👩‍👧‍👦"},
		{"combining accents", "é"}, // e + combining acute
		{"surrogate-range", "\U0001F600\U0001F601"},
		{"mixed unicode and reserved", "filter&q=こんにちは"},
		{"long repeated reserved", strings.Repeat("&", 64)},
	}

	for _, tc := range valueCases {
		t.Run("value/"+tc.name, func(t *testing.T) {
			src := Outer{Field: tc.val, Inner: Inner{Name: "safe"}}

			marshaled, err := MarshalDeepObject(src, "p")
			require.NoError(t, err)

			var dst Outer
			assertDeepObjectWireSafe(t, marshaled, "p", &dst, src)
		})
	}

	// Adversarial map-key cases. JSON-encoded structs cannot produce
	// arbitrary keys, but map[string]string can, and that's a real user
	// pattern (filters[name]=... where the filter key comes from a user).
	keyCases := []struct {
		name string
		key  string
	}{
		{"plain ascii", "name"},
		{"space in key", "first name"},
		{"ampersand in key", "a&b"},
		{"equals in key", "a=b"},
		{"dollar prefix", "$eq"},
		{"non-ascii key", "名前"},
		{"emoji key", "🔑"},
		{"reserved kitchen sink key", "&=?#+;,/:@"},
	}

	for _, tc := range keyCases {
		t.Run("key/"+tc.name, func(t *testing.T) {
			src := map[string]string{tc.key: "safe"}

			marshaled, err := MarshalDeepObject(src, "p")
			require.NoError(t, err)

			var dst map[string]string
			assertDeepObjectWireSafe(t, marshaled, "p", &dst, src)
		})
	}

	// Adversarial param-name. The codegen emits the parameter name as
	// declared in the OpenAPI spec, which is usually a safe identifier, but
	// nothing in the spec forbids spaces or non-ASCII names — and the
	// marshaller prepends the name to each fragment without escaping.
	paramNameCases := []string{
		"plain",
		"with space",
		"with&amp",
		"フィルター",
		"🔥",
	}
	for _, pn := range paramNameCases {
		t.Run("paramName/"+pn, func(t *testing.T) {
			src := map[string]string{"name": "safe"}

			marshaled, err := MarshalDeepObject(src, pn)
			require.NoError(t, err)

			// Marshaled output must be 7-bit ASCII regardless of paramName
			// content. We can't use the full helper here because the helper
			// checks for `paramName+"["` literally in parsed keys; once
			// encoded, the prefix is the percent-encoded form. Just check the
			// ASCII invariant and that the output parses.
			if i := strings.IndexFunc(marshaled, func(r rune) bool {
				return r > unicode.MaxASCII
			}); i >= 0 {
				t.Fatalf("non-ASCII rune at byte offset %d in paramName-prefixed output; raw=%q", i, marshaled)
			}

			u, err := url.Parse("http://example.test/path")
			require.NoError(t, err)
			u.RawQuery = marshaled
			parsedURL, err := url.Parse(u.String())
			require.NoError(t, err, "URL round-trip failed; raw=%q", marshaled)
			require.Empty(t, parsedURL.Fragment, "unexpected fragment; raw=%q", marshaled)
		})
	}

	// Non-ASCII assertion: the issue text spells out the exact expected
	// percent-encoded form for "こんにちは". Lock that in so we don't drift to
	// some other encoder.
	t.Run("non-ascii uses utf-8 percent-encoding (RFC3986 §2.5)", func(t *testing.T) {
		src := map[string]string{"name": "こんにちは"}
		marshaled, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		// "こんにちは" → E3 81 93 E3 82 93 E3 81 AB E3 81 A1 E3 81 AF.
		// Each byte becomes %XX; url.QueryEscape uses uppercase hex.
		assert.Contains(t, marshaled,
			"%E3%81%93%E3%82%93%E3%81%AB%E3%81%A1%E3%81%AF",
			"expected UTF-8 percent-encoded value; got %q", marshaled)
	})
}

// TestDeepObject_InterfaceDestination covers binding into
// map[string]interface{}, the type generated for a deepObject parameter
// declared with `additionalProperties: true`. There is no type information
// to bind against, so leaves are typed by JSON-scalar inference and
// consecutive integer subscripts become []interface{}.
// See https://github.com/oapi-codegen/runtime/issues/138 and
// https://github.com/oapi-codegen/oapi-codegen/issues/2177
func TestDeepObject_InterfaceDestination(t *testing.T) {
	params, err := url.ParseQuery(strings.Join([]string{
		"properties[vaccinated]=true",
		"properties[color]=black",
		"properties[coat_length]=large",
		"properties[weight]=12.5",
		"properties[zip]=00714",
		"properties[chipped]=null",
		"properties[owner][name]=alice",
		"properties[owner][phones][0]=555-0100",
		"properties[owner][phones][1]=555-0101",
		"properties[scores][0]=1",
		"properties[scores][2]=3",
	}, "&"))
	require.NoError(t, err)

	want := map[string]interface{}{
		"vaccinated":  true,
		"color":       "black",
		"coat_length": "large",
		"weight":      12.5,
		// Not a valid JSON number (leading zero), so it stays a string.
		"zip":     "00714",
		"chipped": nil,
		"owner": map[string]interface{}{
			"name":   "alice",
			"phones": []interface{}{"555-0100", "555-0101"},
		},
		// Non-consecutive subscripts are not an array; they stay a map.
		"scores": map[string]interface{}{"0": 1.0, "2": 3.0},
	}

	var dst map[string]interface{}
	require.NoError(t, UnmarshalDeepObject(&dst, "properties", params))
	assert.Equal(t, want, dst)

	// The generated params struct field for an optional parameter is a
	// pointer; make sure that path allocates and binds too.
	var pdst *map[string]interface{}
	require.NoError(t, UnmarshalDeepObject(&pdst, "properties", params))
	require.NotNil(t, pdst)
	assert.Equal(t, want, *pdst)
}

// TestMarshalDeepObject_NilAndEmpty verifies that nil and empty nilable types
// (maps and slices, both directly and via pointer) produce the empty string
// from MarshalDeepObject. An absent/empty parameter must not add any
// query-string contribution.
func TestMarshalDeepObject_NilAndEmpty(t *testing.T) {
	type testCase struct {
		name  string
		input interface{}
	}
	cases := []testCase{
		// interface-typed nil / empty — handled by the pre-check in MarshalDeepObject
		{"nil map[string]interface{}", (map[string]interface{})(nil)},
		{"empty map[string]interface{}", map[string]interface{}{}},
		{"nil []interface{}", ([]interface{})(nil)},
		{"empty []interface{}", []interface{}{}},
		// concrete-typed nil / empty maps
		{"nil map[string]string", (map[string]string)(nil)},
		{"empty map[string]string", map[string]string{}},
		{"nil map[string]int", (map[string]int)(nil)},
		{"empty map[string]int", map[string]int{}},
		// concrete-typed nil / empty slices
		{"nil []string", ([]string)(nil)},
		{"empty []string", []string{}},
		{"nil []int", ([]int)(nil)},
		{"empty []int", []int{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MarshalDeepObject(tc.input, "p")
			require.NoError(t, err)
			assert.Equal(t, "", got, "expected empty string for nil/empty nilable type")
		})
	}
	for _, tc := range []testCase{
		// nil pointers to maps and slices
		{"nil *map[string]string", (*map[string]string)(nil)},
		{"nil *[]string", (*[]string)(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := MarshalDeepObject(tc.input, "p")
			require.NoError(t, err)
			assert.Equal(t, "p[]=null", got, "nil pointers are still serialized as null")
		})
	}
}

// TestDeepObject_InterfaceRoundTrip verifies that a map[string]interface{}
// serialized by MarshalDeepObject binds back to an equal value.
func TestDeepObject_InterfaceRoundTrip(t *testing.T) {
	src := map[string]interface{}{
		"vaccinated": true,
		"color":      "black",
		"weight":     12.5,
		"chipped":    nil,
		"owner": map[string]interface{}{
			"name":   "alice",
			"phones": []interface{}{"555-0100", "555-0101"},
		},
	}

	marshaled, err := MarshalDeepObject(src, "properties")
	require.NoError(t, err)

	var dst map[string]interface{}
	assertDeepObjectWireSafe(t, marshaled, "properties", &dst, src)
}

func TestDeepObject_UUIDFields(t *testing.T) {
	type UUIDObject struct {
		ID    uuid.UUID  `json:"id"`
		Owner *uuid.UUID `json:"owner,omitempty"`
	}
	id := uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
	owner := uuid.MustParse("6ba7b811-9dad-11d1-80b4-00c04fd430c8")

	t.Run("uuid values bind", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[id]", id.String())
		params.Set("p[owner]", owner.String())

		var dst UUIDObject
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, UUIDObject{ID: id, Owner: &owner}, dst)
	})

	t.Run("invalid uuid returns error", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[id]", "not-a-uuid")

		var dst UUIDObject
		err := UnmarshalDeepObject(&dst, "p", params)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid UUID")
	})

	t.Run("array without TextUnmarshaler is unhandled", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[pair]", "a")

		var dst struct {
			Pair [2]string `json:"pair"`
		}
		err := UnmarshalDeepObject(&dst, "p", params)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unhandled type")
	})
}

func TestDeepObject_IntegerOverflow(t *testing.T) {
	type IntObject struct {
		I8  int8  `json:"i8"`
		I32 int32 `json:"i32"`
	}

	t.Run("values at the bounds of the destination bind", func(t *testing.T) {
		params := url.Values{}
		params.Set("p[i8]", "-128")
		params.Set("p[i32]", "2147483647")

		var dst IntObject
		err := UnmarshalDeepObject(&dst, "p", params)
		require.NoError(t, err)
		assert.Equal(t, IntObject{I8: -128, I32: 2147483647}, dst)
	})

	for _, tc := range []struct{ field, value string }{
		{"i8", "128"},
		{"i8", "-129"},
		{"i32", "2147483648"},
	} {
		t.Run("overflowing "+tc.field+"="+tc.value+" returns error", func(t *testing.T) {
			params := url.Values{}
			params.Set("p["+tc.field+"]", tc.value)

			var dst IntObject
			err := UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "overflows")
		})
	}
}

// The unsigned integer kinds bind as the signed ones do, as properties and as
// array elements: https://github.com/oapi-codegen/runtime/issues/224
func TestDeepObject_UnsignedIntegers(t *testing.T) {
	type Count uint16
	type Page struct {
		Limit  uint32   `json:"limit"`
		Offset *uint    `json:"offset,omitempty"`
		Small  uint8    `json:"small"`
		Named  Count    `json:"named"`
		Max    uint64   `json:"max"`
		IDs    []uint64 `json:"ids"`
	}

	t.Run("round trip", func(t *testing.T) {
		offset := uint(3)
		src := Page{Limit: 10, Offset: &offset, Small: 255, Named: 7, Max: math.MaxUint64, IDs: []uint64{1, 2}}

		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[ids][0]=1&p[ids][1]=2&p[limit]=10&p[max]=18446744073709551615&p[named]=7&p[offset]=3&p[small]=255", wire)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var dst Page
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, src, dst)

		var bound Page
		require.NoError(t, BindQueryParameterWithOptions("deepObject", true, true, "p", params, &bound, BindQueryParameterOptions{}))
		assert.Equal(t, src, bound)
	})

	t.Run("array given by a repeated key or by one value", func(t *testing.T) {
		for query, want := range map[string][]uint64{
			"p[ids]=1&p[ids]=2": {1, 2},
			"p[ids]=1":          {1},
		} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Page
			require.NoError(t, UnmarshalDeepObject(&dst, "p", params), query)
			assert.Equal(t, want, dst.IDs, query)
		}
	})

	for query, wantErr := range map[string]string{
		"p[small]=256":                "overflows",
		"p[named]=65536":              "overflows",
		"p[limit]=4294967296":         "overflows",
		"p[max]=18446744073709551616": "expected a valid unsigned int",
		"p[limit]=-1":                 "expected a valid unsigned int",
		"p[limit]=1.5":                "expected a valid unsigned int",
		"p[limit]=":                   "expected a valid unsigned int",
		"p[offset]=abc":               "expected a valid unsigned int",
		"p[ids][0]=1&p[ids][1]=x":     "expected a valid unsigned int",
	} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Page
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), wantErr)
		})
	}
}

// A []byte is a string with format: byte. It is written as base64 text and
// read back from it: https://github.com/oapi-codegen/runtime/issues/225
func TestDeepObject_ByteSlice(t *testing.T) {
	type Raw []byte
	type Blob struct {
		Name  string   `json:"name"`
		Data  []byte   `json:"data"`
		Opt   *[]byte  `json:"opt,omitempty"`
		Named Raw      `json:"named"`
		Parts [][]byte `json:"parts"`
	}

	t.Run("round trip", func(t *testing.T) {
		// 0xfb 0xff is "+/8=" in base64, each character of which has to be
		// escaped in a query string.
		src := Blob{
			Name:  "x",
			Data:  []byte("abc"),
			Opt:   &[]byte{0xfb, 0xff},
			Named: Raw("hi"),
			Parts: [][]byte{[]byte("a"), {}, []byte("b")},
		}

		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[data]=YWJj&p[name]=x&p[named]=aGk%3D&p[opt]=%2B%2F8%3D&p[parts][0]=YQ%3D%3D&p[parts][1]=&p[parts][2]=Yg%3D%3D", wire)

		var dst Blob
		assertDeepObjectWireSafe(t, wire, "p", &dst, src)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var bound Blob
		require.NoError(t, BindQueryParameterWithOptions("deepObject", true, true, "p", params, &bound, BindQueryParameterOptions{}))
		assert.Equal(t, src, bound)
	})

	// The same alphabets and padding that the other styles accept.
	t.Run("unpadded and URL-safe text", func(t *testing.T) {
		for _, text := range []string{"+/8=", "+/8", "-_8=", "-_8"} {
			params := url.Values{}
			params.Set("p[data]", text)

			var dst Blob
			require.NoError(t, UnmarshalDeepObject(&dst, "p", params), text)
			assert.Equal(t, []byte{0xfb, 0xff}, dst.Data, text)
		}
	})

	t.Run("text which is not base64 is an error", func(t *testing.T) {
		for _, query := range []string{"p[data]=a*b", "p[opt]=a*b", "p[named]=a*b", "p[parts][0]=a*b"} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Blob
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err, query)
			assert.Contains(t, err.Error(), "base64", query)
		}
	})

	// "null" is what versions before v1.11.0 wrote for a nil []byte in a
	// field without omitempty, so it is no bytes, and not the three bytes
	// which it is the base64 text of. The README describes this limit.
	t.Run("null and empty values are no bytes", func(t *testing.T) {
		for _, query := range []string{"p[data]=", "p[data]=null"} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Blob
			require.NoError(t, UnmarshalDeepObject(&dst, "p", params), query)
			assert.Empty(t, dst.Data, query)
		}

		params, err := url.ParseQuery("p[opt]=null")
		require.NoError(t, err)

		var dst Blob
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Nil(t, dst.Opt)
	})

	// It was an error before too, for want of a case for uint8.
	t.Run("elements are an error", func(t *testing.T) {
		for _, query := range []string{"p[data][0]=97", "p[data]=YQ&p[data]=Yg", "p[named][0]=97"} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Blob
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err, query)
			assert.Contains(t, err.Error(), "got subscripts", query)
		}
	})
}

// nullAwareBinder is a type which reads the text "null" itself.
type nullAwareBinder struct {
	Text string
}

func (b *nullAwareBinder) Bind(src string) error {
	b.Text = "bound:" + src
	return nil
}

func (b nullAwareBinder) MarshalJSON() ([]byte, error) {
	return json.Marshal(b.Text)
}

// selfMarshaledObject writes an object of its own, with a null in it.
type selfMarshaledObject struct {
	Hidden *int `json:"hidden"`
}

func (selfMarshaledObject) MarshalJSON() ([]byte, error) {
	return []byte(`{"a":null,"hidden":null}`), nil
}

// A nil pointer, slice, map or interface in a struct field is left out of the
// query string, and the "null" that versions before v1.11.0 wrote for it still
// reads as a field which is not set:
// https://github.com/oapi-codegen/runtime/issues/226
func TestDeepObject_NilFields(t *testing.T) {
	type Inner struct {
		A string `json:"a"`
		B *int   `json:"b"`
	}
	type Filter struct {
		Op     string            `json:"op"`
		Name   *string           `json:"name"`
		Count  *int              `json:"count"`
		Limit  *uint32           `json:"limit"`
		Flag   *bool             `json:"flag"`
		Ratio  *float64          `json:"ratio"`
		ID     *uuid.UUID        `json:"id"`
		When   *time.Time        `json:"when"`
		Day    *types.Date       `json:"day"`
		Binder *MockBinder       `json:"binder"`
		Vals   []string          `json:"vals"`
		PVals  *[]string         `json:"pvals"`
		Data   []byte            `json:"data"`
		Meta   map[string]string `json:"meta"`
		PMeta  *map[string]int   `json:"pmeta"`
		Sub    *Inner            `json:"sub"`
		Any    interface{}       `json:"any"`
	}

	// What versions before v1.11.0 wrote for Filter{Op: "eq"}.
	const nullWire = "p[any]=null&p[binder]=null&p[count]=null&p[data]=null&p[day]=null&p[flag]=null&p[id]=null&p[limit]=null&p[meta]=null&p[name]=null&p[op]=eq&p[pmeta]=null&p[pvals]=null&p[ratio]=null&p[sub]=null&p[vals]=null&p[when]=null"

	t.Run("nil fields are left out", func(t *testing.T) {
		src := Filter{Op: "eq"}

		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[op]=eq", wire)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var dst Filter
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, src, dst)
	})

	t.Run("an object with nothing but nil fields writes nothing", func(t *testing.T) {
		wire, err := MarshalDeepObject(Inner{}, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[a]=", wire)

		type AllNil struct {
			A *string  `json:"a"`
			B []string `json:"b"`
		}
		wire, err = MarshalDeepObject(AllNil{}, "p")
		require.NoError(t, err)
		assert.Empty(t, wire)

		wire, err = MarshalDeepObject(&AllNil{}, "p")
		require.NoError(t, err)
		assert.Empty(t, wire)
	})

	t.Run("nil fields of nested objects are left out", func(t *testing.T) {
		type Outer struct {
			Sub   *Inner           `json:"sub"`
			Items []Inner          `json:"items"`
			ByKey map[string]Inner `json:"byKey"`
			Any   interface{}      `json:"any"`
		}
		src := Outer{
			Sub:   &Inner{A: "x"},
			Items: []Inner{{A: "y"}, {A: "z"}},
			ByKey: map[string]Inner{"k": {A: "w"}},
			Any:   Inner{A: "v"},
		}

		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[any][a]=v&p[byKey][k][a]=w&p[items][0][a]=y&p[items][1][a]=z&p[sub][a]=x", wire)

		// As StyleParamWithOptions passes an array on.
		wire, err = MarshalDeepObject([]interface{}{Inner{A: "y"}, &Inner{A: "z"}}, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[0][a]=y&p[1][a]=z", wire)
	})

	// Leaving these out would move the elements of the array, and lose the
	// key of the map, so they are written as before, and read back as nil.
	t.Run("a nil array element or map value is still written", func(t *testing.T) {
		one := 1
		type Holder struct {
			Ptrs  []*int                 `json:"ptrs"`
			ByKey map[string]*int        `json:"byKey"`
			Any   map[string]interface{} `json:"any"`
		}
		src := Holder{
			Ptrs:  []*int{nil, &one},
			ByKey: map[string]*int{"a": nil, "b": &one},
			Any:   map[string]interface{}{"c": nil},
		}

		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[any][c]=null&p[byKey][a]=null&p[byKey][b]=1&p[ptrs][0]=null&p[ptrs][1]=1", wire)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var dst Holder
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, src, dst)
	})

	t.Run("a type which writes its own JSON is written as it marshals", func(t *testing.T) {
		type Holder struct {
			Own selfMarshaledObject `json:"own"`
		}
		wire, err := MarshalDeepObject(Holder{}, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[own][a]=null&p[own][hidden]=null", wire)
	})

	t.Run("MarshalDeepObjectWritesNilFields restores null", func(t *testing.T) {
		MarshalDeepObjectWritesNilFields = true
		t.Cleanup(func() { MarshalDeepObjectWritesNilFields = false })

		wire, err := MarshalDeepObject(Filter{Op: "eq"}, "p")
		require.NoError(t, err)
		assert.Equal(t, nullWire, wire)
	})

	t.Run("null reads as a field which is not set", func(t *testing.T) {
		params, err := url.ParseQuery(nullWire)
		require.NoError(t, err)

		var dst Filter
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))

		// A string is the exception: "null" is text which it can hold, and
		// nothing tells the two apart. The README describes this limit.
		require.NotNil(t, dst.Name)
		assert.Equal(t, "null", *dst.Name)
		dst.Name = nil

		// A slice and a map with nothing in them, as before.
		assert.Empty(t, dst.Vals)
		assert.Empty(t, dst.Data)
		assert.Empty(t, dst.Meta)
		dst.Vals, dst.Data, dst.Meta = nil, nil, nil

		assert.Equal(t, Filter{Op: "eq"}, dst)

		var bound Filter
		require.NoError(t, BindQueryParameterWithOptions("deepObject", true, true, "p", params, &bound, BindQueryParameterOptions{}))
		assert.Nil(t, bound.Count)
		assert.Nil(t, bound.Sub)
	})

	t.Run("null is still an error for a field which is not optional", func(t *testing.T) {
		type Required struct {
			Count int       `json:"count"`
			Flag  bool      `json:"flag"`
			ID    uuid.UUID `json:"id"`
		}
		for _, query := range []string{"p[count]=null", "p[flag]=null", "p[id]=null"} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Required
			require.Error(t, UnmarshalDeepObject(&dst, "p", params), query)
		}
	})

	t.Run("a type which reads null itself is given it", func(t *testing.T) {
		type Holder struct {
			Own *nullAwareBinder `json:"own"`
		}
		params, err := url.ParseQuery("p[own]=null")
		require.NoError(t, err)

		var dst Holder
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		require.NotNil(t, dst.Own)
		assert.Equal(t, "bound:null", dst.Own.Text)
	})

	t.Run("other values of optional fields bind as before", func(t *testing.T) {
		params, err := url.ParseQuery("p[name]=a&p[count]=2&p[sub][a]=x&p[pvals]=v&p[pmeta][k]=1&p[sub][b]=null")
		require.NoError(t, err)

		var dst Filter
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		name, count := "a", 2
		assert.Equal(t, Filter{
			Name:  &name,
			Count: &count,
			PVals: &[]string{"v"},
			PMeta: &map[string]int{"k": 1},
			Sub:   &Inner{A: "x"},
		}, dst)

		params, err = url.ParseQuery("p[count]=abc")
		require.NoError(t, err)
		require.Error(t, UnmarshalDeepObject(&dst, "p", params))
	})
}

// Input which does not have the shape of the destination is an error: a value
// where the destination is an object, or subscripts where it is read from one
// value: https://github.com/oapi-codegen/runtime/issues/227
func TestDeepObject_ShapeMismatch(t *testing.T) {
	type Inner struct {
		A string `json:"a"`
	}
	type Outer struct {
		Sub    Inner             `json:"sub"`
		PSub   *Inner            `json:"psub"`
		Items  []Inner           `json:"items"`
		Tags   map[string]string `json:"tags"`
		Name   string            `json:"name"`
		PName  *string           `json:"pname"`
		Count  int               `json:"count"`
		Limit  uint              `json:"limit"`
		Ratio  float64           `json:"ratio"`
		Flag   bool              `json:"flag"`
		When   time.Time         `json:"when"`
		Day    types.Date        `json:"day"`
		ID     uuid.UUID         `json:"id"`
		Binder MockBinder        `json:"binder"`
		ByInt  map[int]string    `json:"byInt"`
	}

	for query, wantErr := range map[string]string{
		"p[sub]=foo":                "expected an object, got the value 'foo'",
		"p[psub]=foo":               "expected an object, got the value 'foo'",
		"p[items][0]=foo":           "expected an object, got the value 'foo'",
		"p[items]=foo":              "expected an object, got the value 'foo'",
		"p[items]=foo&p[items]=bar": "expected an object, got the value 'foo'",
		"p[tags]=foo":               "expected an object, got the value 'foo'",
		"p[byInt]=foo":              "expected an object, got the value 'foo'",
		"p[name][x]=foo":            "expected a value for a destination of type string, got subscripts",
		"p[name][0]=foo":            "expected a value for a destination of type string, got subscripts",
		"p[name]=foo&p[name]=bar":   "expected a value for a destination of type string, got subscripts",
		"p[pname][x]=foo":           "expected a value for a destination of type string, got subscripts",
		"p[count][x]=1":             "got subscripts",
		"p[limit][x]=1":             "got subscripts",
		"p[ratio][x]=1":             "got subscripts",
		"p[flag][x]=true":           "got subscripts",
		"p[when][x]=2024-01-15":     "got subscripts",
		"p[day][x]=2024-01-15":      "got subscripts",
		"p[id][x]=1":                "got subscripts",
		"p[binder][x]=2024-01-15":   "got subscripts",
	} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Outer
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), wantErr)

			var bound Outer
			require.Error(t, BindQueryParameterWithOptions("deepObject", true, true, "p", params, &bound, BindQueryParameterOptions{}))
		})
	}

	// An empty value and "null" stand for nothing, so they are an object
	// with no properties, as they are an array with no elements.
	t.Run("empty and null values are an object with no properties", func(t *testing.T) {
		for _, query := range []string{"p[sub]=", "p[sub]=null", "p[tags]=", "p[tags]=null", "p[psub]="} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Outer
			require.NoError(t, UnmarshalDeepObject(&dst, "p", params), query)
			assert.Empty(t, dst.Sub, query)
			assert.Empty(t, dst.Tags, query)
		}

		params, err := url.ParseQuery("p[items][0]=null&p[items][1][a]=x")
		require.NoError(t, err)

		var dst Outer
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, []Inner{{}, {A: "x"}}, dst.Items)
	})

	t.Run("matching shapes still bind", func(t *testing.T) {
		params, err := url.ParseQuery("p[sub][a]=x&p[psub][a]=y&p[items][0][a]=z&p[tags][k]=v&p[name]=n&p[pname]=m&p[count]=1")
		require.NoError(t, err)

		var dst Outer
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		pname := "m"
		assert.Equal(t, Outer{
			Sub:   Inner{A: "x"},
			PSub:  &Inner{A: "y"},
			Items: []Inner{{A: "z"}},
			Tags:  map[string]string{"k": "v"},
			Name:  "n",
			PName: &pname,
			Count: 1,
		}, dst)
	})
}

// A nullable.Nullable[T] is a map[bool]T. It is read as the T it wraps, from
// a value or from subscripts, and "null" is the null which it exists to hold.
func TestDeepObject_Nullable(t *testing.T) {
	type Inner struct {
		A string `json:"a"`
	}
	type Filter struct {
		Op    string                        `json:"op"`
		Count nullable.Nullable[int]        `json:"count,omitempty"`
		Name  nullable.Nullable[string]     `json:"name,omitempty"`
		Tags  nullable.Nullable[[]string]   `json:"tags,omitempty"`
		Sub   nullable.Nullable[Inner]      `json:"sub,omitempty"`
		Day   nullable.Nullable[types.Date] `json:"day,omitempty"`
	}

	roundTrip := func(t *testing.T, src Filter, wantWire string) Filter {
		t.Helper()
		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, wantWire, wire)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var dst Filter
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, src, dst)

		var bound Filter
		require.NoError(t, BindQueryParameterWithOptions("deepObject", true, true, "p", params, &bound, BindQueryParameterOptions{}))
		assert.Equal(t, src, bound)
		return dst
	}

	t.Run("values", func(t *testing.T) {
		roundTrip(t, Filter{
			Op:    "eq",
			Count: nullable.NewNullableWithValue(3),
			Name:  nullable.NewNullableWithValue("x"),
			Tags:  nullable.NewNullableWithValue([]string{"a", "b"}),
			Sub:   nullable.NewNullableWithValue(Inner{A: "y"}),
			Day:   nullable.NewNullableWithValue(types.Date{Time: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)}),
		}, "p[count]=3&p[day]=2024-01-15&p[name]=x&p[op]=eq&p[sub][a]=y&p[tags][0]=a&p[tags][1]=b")
	})

	t.Run("null", func(t *testing.T) {
		dst := roundTrip(t, Filter{
			Op:    "eq",
			Count: nullable.NewNullNullable[int](),
			Name:  nullable.NewNullNullable[string](),
			Tags:  nullable.NewNullNullable[[]string](),
			Sub:   nullable.NewNullNullable[Inner](),
			Day:   nullable.NewNullNullable[types.Date](),
		}, "p[count]=null&p[day]=null&p[name]=null&p[op]=eq&p[sub]=null&p[tags]=null")
		assert.True(t, dst.Count.IsNull())
		// Unlike a *string, which reads "null" as text. The README
		// describes this.
		assert.True(t, dst.Name.IsNull())
	})

	t.Run("unspecified", func(t *testing.T) {
		dst := roundTrip(t, Filter{Op: "eq"}, "p[op]=eq")
		assert.False(t, dst.Count.IsSpecified())
		assert.False(t, dst.Sub.IsSpecified())
	})

	t.Run("array given by a repeated key or by one value", func(t *testing.T) {
		for query, want := range map[string][]string{
			"p[tags]=a&p[tags]=b": {"a", "b"},
			"p[tags]=a":           {"a"},
			"p[tags]=":            {},
		} {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Filter
			require.NoError(t, UnmarshalDeepObject(&dst, "p", params), query)
			assert.Equal(t, nullable.NewNullableWithValue(want), dst.Tags, query)
		}
	})

	for query, wantErr := range map[string]string{
		"p[count]=abc":    "expected a valid int",
		"p[count]=":       "expected a valid int",
		"p[day]=x":        "cannot parse",
		"p[sub]=foo":      "expected an object, got the value 'foo'",
		"p[sub][zzz]=1":   "field [zzz] is not present in destination object",
		"p[tags][x]=a":    "consecutive indices",
		"p[count][x]=1":   "unhandled map key type",
		"p[name][true]=a": "unhandled map key type",
	} {
		t.Run(query, func(t *testing.T) {
			params, err := url.ParseQuery(query)
			require.NoError(t, err)

			var dst Filter
			err = UnmarshalDeepObject(&dst, "p", params)
			require.Error(t, err)
			assert.Contains(t, err.Error(), wantErr)
		})
	}

	t.Run("as the whole parameter", func(t *testing.T) {
		src := nullable.NewNullableWithValue(Inner{A: "y"})
		wire, err := MarshalDeepObject(src, "p")
		require.NoError(t, err)
		assert.Equal(t, "p[a]=y", wire)

		params, err := url.ParseQuery(wire)
		require.NoError(t, err)

		var dst nullable.Nullable[Inner]
		require.NoError(t, UnmarshalDeepObject(&dst, "p", params))
		assert.Equal(t, src, dst)
	})
}
