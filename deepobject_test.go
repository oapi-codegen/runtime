package runtime

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	// single value must not become an array of one uint8. Its base64 text is
	// not decoded yet either:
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
		assert.Empty(t, dst.Data)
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
