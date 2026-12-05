package runtime

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/oapi-codegen/nullable"
	"github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBindURLForm(t *testing.T) {
	type testSubStruct struct {
		Int                  int               `json:"int"`
		String               string            `json:"string"`
		AdditionalProperties map[string]string `json:"-"`
	}
	type testStruct struct {
		Int             int              `json:"int"`
		Bool            bool             `json:"bool,omitempty"`
		String          string           `json:"string"`
		IntSlice        []int            `json:"int_slice"`
		Struct          testSubStruct    `json:"struct"`
		StructSlice     []testSubStruct  `json:"struct_slice"`
		OptInt          *int             `json:"opt_int,omitempty"`
		OptBool         *bool            `json:"opt_bool,omitempty"`
		OptString       *string          `json:"opt_string,omitempty"`
		OptStruct       *testSubStruct   `json:"opt_struct,omitempty"`
		OptStructSlice  *[]testSubStruct `json:"opt_struct_slice,omitempty"`
		NotSerializable int              `json:"-"`
		unexported      int              //nolint:unused
	}

	testCases := map[string]testStruct{
		"int=123":                             {Int: 123},
		"bool=true":                           {Bool: true},
		"string=example":                      {String: "example"},
		"int_slice=1&int_slice=2&int_slice=3": {IntSlice: []int{1, 2, 3}},
		"int_slice[]=1&int_slice[]=2&int_slice[]=3":    {IntSlice: []int{1, 2, 3}},
		"int_slice[2]=3&int_slice[1]=2&int_slice[0]=1": {IntSlice: []int{1, 2, 3}},
		"struct[int]=789&struct[string]=abc":           {Struct: testSubStruct{Int: 789, String: "abc"}},
		"struct_slice[0][int]=3&struct_slice[0][string]=a&struct_slice[1][int]=2&struct_slice[1][string]=b&struct_slice[2][int]=1&struct_slice[2][string]=c": {
			StructSlice: []testSubStruct{{Int: 3, String: "a"}, {Int: 2, String: "b"}, {Int: 1, String: "c"}},
		},
		"opt_int=456":    {OptInt: func(v int) *int { return &v }(456)},
		"opt_bool=true":  {OptBool: func(v bool) *bool { return &v }(true)},
		"opt_string=def": {OptString: func(v string) *string { return &v }("def")},
		"opt_struct[int]=456&opt_struct[string]=def": {OptStruct: &testSubStruct{Int: 456, String: "def"}},
		"opt_struct_slice[0][int]=123&opt_struct_slice[0][string]=abc&opt_struct_slice[1][int]=456&opt_struct_slice[1][string]=def": {
			OptStructSlice: &([]testSubStruct{{Int: 123, String: "abc"}, {Int: 456, String: "def"}}),
		},
		"opt_struct[additional_property]=123": {
			OptStruct: &testSubStruct{AdditionalProperties: map[string]string{"additional_property": "123"}},
		},
	}

	for k, v := range testCases {
		values, err := url.ParseQuery(k)
		assert.NoError(t, err)
		var result testStruct
		err = BindForm(&result, values, nil, nil)
		assert.NoError(t, err)
		assert.Equal(t, v, result)
	}
}

// formEncodingRow is an encoding which a property of a form body can declare.
type formEncodingRow struct {
	name     string
	encoding RequestBodyEncoding
	// none is the row for a property with no encoding at all.
	none bool
	// delimiter separates the elements of an array which the encoding
	// writes as a single value, and is empty for one which it does not.
	delimiter string
}

// encodings gives the row's encoding to each of the named properties.
func (row formEncodingRow) encodings(properties ...string) map[string]RequestBodyEncoding {
	if row.none {
		return nil
	}
	encodings := make(map[string]RequestBodyEncoding, len(properties))
	for _, property := range properties {
		encodings[property] = row.encoding
	}
	return encodings
}

// formEncodingRows is every one of them: none, the entry which sets neither
// style nor explode, each style with explode unset, on and off, and a JSON
// content type. They are the rows of the matrix tests below, which cover
// oapi-codegen issue #2676 and runtime issue #202.
func formEncodingRows() []formEncodingRow {
	yes, no := true, false
	return []formEncodingRow{
		{name: "no encoding", none: true},
		{name: "no style", encoding: RequestBodyEncoding{}},
		{name: "form", encoding: RequestBodyEncoding{Style: "form"}},
		{name: "form/explode", encoding: RequestBodyEncoding{Style: "form", Explode: &yes}},
		{name: "form/no explode", encoding: RequestBodyEncoding{Style: "form", Explode: &no}, delimiter: ","},
		{name: "explode alone", encoding: RequestBodyEncoding{Explode: &yes}},
		{name: "no explode alone", encoding: RequestBodyEncoding{Explode: &no}, delimiter: ","},
		{name: "spaceDelimited", encoding: RequestBodyEncoding{Style: "spaceDelimited"}, delimiter: " "},
		{name: "spaceDelimited/explode", encoding: RequestBodyEncoding{Style: "spaceDelimited", Explode: &yes}},
		{name: "spaceDelimited/no explode", encoding: RequestBodyEncoding{Style: "spaceDelimited", Explode: &no}, delimiter: " "},
		{name: "pipeDelimited", encoding: RequestBodyEncoding{Style: "pipeDelimited"}, delimiter: "|"},
		{name: "pipeDelimited/explode", encoding: RequestBodyEncoding{Style: "pipeDelimited", Explode: &yes}},
		{name: "pipeDelimited/no explode", encoding: RequestBodyEncoding{Style: "pipeDelimited", Explode: &no}, delimiter: "|"},
		{name: "deepObject", encoding: RequestBodyEncoding{Style: "deepObject"}},
		{name: "deepObject/explode", encoding: RequestBodyEncoding{Style: "deepObject", Explode: &yes}},
		{name: "json", encoding: RequestBodyEncoding{ContentType: "application/json"}},
	}
}

// TestBindFormEncodedArrays: under every encoding an array property can
// declare (the rows), every way a client may write the array (the columns)
// binds to the same value, whether the property is required, optional or
// nullable.
func TestBindFormEncodedArrays(t *testing.T) {
	// Topics is named by its form tag, which is also the key of its encoding.
	type body struct {
		Topics []string                    `form:"topics" json:"renamedTopics"`
		Counts *[]int                      `json:"counts,omitempty"`
		Tags   nullable.Nullable[[]string] `json:"tags,omitempty"`
	}

	// The elements hold characters which form encoding escapes, and none
	// which a style delimits by.
	topics := []string{"a+b", "7%off", "x&y=z"}
	counts := []string{"3", "0", "-8"}
	want := body{Topics: topics, Counts: &[]int{3, 0, -8}, Tags: nullable.NewNullableWithValue(topics)}

	// MarshalForm's default, which is also what clients generated before
	// encodings were honored send for every property.
	indexed, err := MarshalForm(want, nil)
	require.NoError(t, err)

	// bind reads a body from values which have been over the wire.
	bind := func(t *testing.T, values url.Values, encodings map[string]RequestBodyEncoding) (body, error) {
		t.Helper()
		parsed, err := url.ParseQuery(values.Encode())
		require.NoError(t, err)
		var got body
		return got, BindForm(&got, parsed, nil, encodings)
	}

	for _, row := range formEncodingRows() {
		encodings := row.encodings("topics", "counts", "tags")
		t.Run(row.name, func(t *testing.T) {
			declared, err := MarshalForm(want, encodings)
			require.NoError(t, err)

			columns := []struct {
				name   string
				values url.Values
			}{
				{"as declared", declared},
				{"indexed keys", indexed},
				{"bracketed keys", url.Values{"topics[]": topics, "counts[]": counts, "tags[]": topics}},
			}
			if row.encoding.ContentType == "" {
				// A JSON value can't be spread over several keys. Every other
				// encoding reads repeated keys, as BindForm does without one,
				// even where the array should have been a single value.
				columns = append(columns, struct {
					name   string
					values url.Values
				}{"repeated keys", url.Values{"topics": topics, "counts": counts, "tags": topics}})
			}
			for _, column := range columns {
				t.Run(column.name, func(t *testing.T) {
					got, err := bind(t, column.values, encodings)
					require.NoError(t, err)
					assert.Equal(t, want, got)
				})
			}

			// A delimited array can't hold its own delimiter inside an
			// element: values arrive decoded, so the element is split. Every
			// other serialization keeps its elements whole.
			t.Run("delimiters inside elements", func(t *testing.T) {
				elements := []string{"a,b", "c d", "e|f"}
				values, err := MarshalForm(body{Topics: elements, Tags: nullable.NewNullableWithValue(elements)}, encodings)
				require.NoError(t, err)
				got, err := bind(t, values, encodings)
				require.NoError(t, err)

				expected := elements
				if row.delimiter != "" {
					expected = strings.Split(strings.Join(elements, row.delimiter), row.delimiter)
				}
				assert.Equal(t, expected, got.Topics)
				assert.Equal(t, nullable.NewNullableWithValue(expected), got.Tags)
			})

			// An empty array is written as an empty value when it is
			// delimited, as [] in JSON and not at all otherwise. Each of
			// those binds without an error, to an array with no elements.
			t.Run("empty array", func(t *testing.T) {
				empty := body{Topics: []string{}, Counts: &[]int{}, Tags: nullable.NewNullableWithValue([]string{})}
				values, err := MarshalForm(empty, encodings)
				require.NoError(t, err)
				got, err := bind(t, values, encodings)
				require.NoError(t, err)
				assert.Empty(t, got.Topics)
				if got.Counts != nil {
					assert.Empty(t, *got.Counts)
				}
				if got.Tags.IsSpecified() {
					assert.Empty(t, got.Tags.MustGet())
				}
			})
		})
	}
}

// TestFormEncodedScalars: a property which is a single value is written as
// that value and read back from it under every encoding (the rows), whatever
// it is made of and whether it is required, optional or nullable (the
// columns). A style only says how an array or an object is laid out.
func TestFormEncodedScalars(t *testing.T) {
	type body struct {
		Label    string                        `json:"label,omitempty"`
		Count    *int                          `json:"count,omitempty"`
		Day      types.Date                    `json:"day,omitempty"`
		OptDay   *types.Date                   `json:"opt_day,omitempty"`
		At       time.Time                     `json:"at,omitempty"`
		ID       types.UUID                    `json:"id,omitempty"`
		Addr     netip.Addr                    `json:"addr,omitempty"`
		IP       net.IP                        `json:"ip,omitempty"`
		Note     nullable.Nullable[string]     `json:"note,omitempty"`
		NullDay  nullable.Nullable[types.Date] `json:"null_day,omitempty"`
		NullAddr nullable.Nullable[netip.Addr] `json:"null_addr,omitempty"`
	}
	count := -8
	day := types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}
	at := time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)
	id := types.UUID{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	addr := netip.MustParseAddr("192.0.2.1")

	columns := []struct {
		name string
		key  string
		// value is the property as a form value, and json as the JSON an
		// application/json encoding carries in its place.
		value string
		json  string
		body  body
	}{
		{"string", "label", "a+b 7%, c|d", `"a+b 7%, c|d"`, body{Label: "a+b 7%, c|d"}},
		{"optional integer", "count", "-8", `-8`, body{Count: &count}},
		{"date", "day", "2026-12-02", `"2026-12-02"`, body{Day: day}},
		{"optional date", "opt_day", "2026-12-02", `"2026-12-02"`, body{OptDay: &day}},
		{"date-time", "at", "2026-12-02T10:30:00Z", `"2026-12-02T10:30:00Z"`, body{At: at}},
		{"uuid", "id", id.String(), `"` + id.String() + `"`, body{ID: id}},
		// A struct and a slice which are neither an object nor an array,
		// because they read and write themselves as text.
		{"text struct", "addr", "192.0.2.1", `"192.0.2.1"`, body{Addr: addr}},
		{"text slice", "ip", "192.0.2.1", `"192.0.2.1"`, body{IP: net.ParseIP("192.0.2.1")}},
		{"nullable string", "note", "a+b=7%", `"a+b=7%"`, body{Note: nullable.NewNullableWithValue("a+b=7%")}},
		{"nullable date", "null_day", "2026-12-02", `"2026-12-02"`, body{NullDay: nullable.NewNullableWithValue(day)}},
		{"nullable text struct", "null_addr", "192.0.2.1", `"192.0.2.1"`, body{NullAddr: nullable.NewNullableWithValue(addr)}},
	}

	for _, row := range formEncodingRows() {
		t.Run(row.name, func(t *testing.T) {
			for _, column := range columns {
				t.Run(column.name, func(t *testing.T) {
					encodings := row.encodings(column.key)
					value := column.value
					if row.encoding.ContentType != "" {
						value = column.json
					}

					wire, err := MarshalForm(column.body, encodings)
					require.NoError(t, err)
					assert.Equal(t, url.Values{column.key: {value}}, wire)

					parsed, err := url.ParseQuery(wire.Encode())
					require.NoError(t, err)
					var got body
					require.NoError(t, BindForm(&got, parsed, nil, encodings))
					assert.Equal(t, column.body, got)
				})
			}
		})
	}
}

func TestBindFormJSONEncodingTargetsField(t *testing.T) {
	type filter struct {
		Label string `json:"label"`
		Age   int    `json:"age"`
	}
	type body struct {
		Filter *filter `form:"search" json:"filter"`
		Label  string  `json:"label"`
	}
	want := body{Filter: &filter{Label: "a+b", Age: 3}, Label: "body + 7%"}
	encodings := map[string]RequestBodyEncoding{
		"search": {ContentType: "application/json; charset=utf-8"},
		"label":  {Style: "form"},
	}
	values, err := MarshalForm(want, encodings)
	require.NoError(t, err)
	parsed, err := url.ParseQuery(values.Encode())
	require.NoError(t, err)
	var got body
	require.NoError(t, BindForm(&got, parsed, nil, encodings))
	assert.Equal(t, want, got)
}

func TestBindFormEncodingKeepsScalarTextDecoding(t *testing.T) {
	type body struct {
		Date types.Date `json:"date"`
	}
	required := true
	encodings := map[string]RequestBodyEncoding{"date": {Required: &required}}
	var got body
	require.NoError(t, BindForm(&got, url.Values{"date": {"2026-12-02"}}, nil, encodings))
	assert.Equal(t, types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}, got.Date)
}

// TestBindURLFormNullable reproduces oapi-codegen/runtime#129: BindForm fails on
// a nullable.Nullable[T] field because Nullable's underlying type is map[bool]T
// and neither bindFormImpl nor BindStringToObjectWithOptions handles maps.
func TestBindURLFormNullable(t *testing.T) {
	type testStruct struct {
		Name nullable.Nullable[string] `json:"name"`
		Age  nullable.Nullable[int]    `json:"age"`
	}

	t.Run("string value is bound", func(t *testing.T) {
		values, err := url.ParseQuery("name=alice")
		require.NoError(t, err)
		var result testStruct
		err = BindForm(&result, values, nil, nil)
		require.NoError(t, err)
		got, err := result.Name.Get()
		require.NoError(t, err)
		assert.Equal(t, "alice", got)
	})

	t.Run("int value is bound", func(t *testing.T) {
		values, err := url.ParseQuery("age=42")
		require.NoError(t, err)
		var result testStruct
		err = BindForm(&result, values, nil, nil)
		require.NoError(t, err)
		got, err := result.Age.Get()
		require.NoError(t, err)
		assert.Equal(t, 42, got)
	})

	t.Run("missing field stays unspecified", func(t *testing.T) {
		var result testStruct
		err := BindForm(&result, url.Values{}, nil, nil)
		require.NoError(t, err)
		assert.False(t, result.Name.IsSpecified())
		assert.False(t, result.Age.IsSpecified())
	})
}

// TestBindURLFormGenericMap covers binding into a non-Nullable map[K]V field
// using the `name[key]=value` form encoding.
func TestBindURLFormGenericMap(t *testing.T) {
	t.Run("string keys, int values", func(t *testing.T) {
		type testStruct struct {
			Attrs map[string]int `json:"attrs"`
		}
		values, err := url.ParseQuery("attrs[a]=1&attrs[b]=2")
		require.NoError(t, err)
		var result testStruct
		err = BindForm(&result, values, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, map[string]int{"a": 1, "b": 2}, result.Attrs)
	})

	t.Run("int keys, string values", func(t *testing.T) {
		type testStruct struct {
			Labels map[int]string `json:"labels"`
		}
		values, err := url.ParseQuery("labels[1]=one&labels[2]=two")
		require.NoError(t, err)
		var result testStruct
		err = BindForm(&result, values, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, map[int]string{1: "one", 2: "two"}, result.Labels)
	})

	t.Run("absent map stays nil", func(t *testing.T) {
		type testStruct struct {
			Attrs map[string]int `json:"attrs"`
		}
		var result testStruct
		err := BindForm(&result, url.Values{}, nil, nil)
		require.NoError(t, err)
		assert.Nil(t, result.Attrs)
	})
}

func TestBindMultipartForm(t *testing.T) {
	var testStruct struct {
		File     types.File    `json:"file"`
		OptFile  *types.File   `json:"opt_file,omitempty"`
		Files    []types.File  `json:"files"`
		OptFiles *[]types.File `json:"opt_files"`
	}

	form, err := makeMultipartFilesForm([]fileData{{field: "file", filename: "123.txt", content: []byte("123")}})
	assert.NoError(t, err)
	err = BindForm(&testStruct, form.Value, form.File, nil)
	assert.NoError(t, err)
	assert.Equal(t, "123.txt", testStruct.File.Filename())
	content, err := testStruct.File.Bytes()
	assert.NoError(t, err)
	assert.Equal(t, []byte("123"), content)

	form, err = makeMultipartFilesForm([]fileData{
		{field: "files", filename: "123.pdf", content: []byte("123")},
		{field: "files", filename: "456.pdf", content: []byte("456")},
		{field: "files", filename: "789.pdf", content: []byte("789")},
	})
	assert.NoError(t, err)
	err = BindForm(&testStruct, form.Value, form.File, nil)
	assert.NoError(t, err)
	assert.Equal(t, 3, len(testStruct.Files))
	assert.Equal(t, "123.pdf", testStruct.Files[0].Filename())
	assert.Equal(t, "456.pdf", testStruct.Files[1].Filename())
	assert.Equal(t, "789.pdf", testStruct.Files[2].Filename())

	form, err = makeMultipartFilesForm([]fileData{{field: "opt_file", filename: "456.png", content: []byte("456")}})
	assert.NoError(t, err)
	err = BindForm(&testStruct, form.Value, form.File, nil)
	assert.NoError(t, err)
	assert.Equal(t, "456.png", testStruct.OptFile.Filename())
	content, err = testStruct.OptFile.Bytes()
	assert.NoError(t, err)
	assert.Equal(t, []byte("456"), content)

	form, err = makeMultipartFilesForm([]fileData{
		{field: "opt_files[2]", filename: "123.pdf", content: []byte("123")},
		{field: "opt_files[1]", filename: "456.pdf", content: []byte("456")},
		{field: "opt_files[0]", filename: "789.pdf", content: []byte("789")},
	})
	assert.NoError(t, err)
	err = BindForm(&testStruct, form.Value, form.File, nil)
	assert.NoError(t, err)
	assert.NotNil(t, testStruct.OptFiles)
	assert.Equal(t, 3, len(*testStruct.OptFiles))
	assert.Equal(t, "789.pdf", (*testStruct.OptFiles)[0].Filename())
	assert.Equal(t, "456.pdf", (*testStruct.OptFiles)[1].Filename())
	assert.Equal(t, "123.pdf", (*testStruct.OptFiles)[2].Filename())
}

func TestMarshalForm(t *testing.T) {
	type testSubStruct struct {
		Int    int    `json:"int"`
		String string `json:"string"`
	}
	type testStruct struct {
		Int             int              `json:"int,omitempty"`
		Bool            bool             `json:"bool,omitempty"`
		String          string           `json:"string,omitempty"`
		IntSlice        []int            `json:"int_slice,omitempty"`
		Struct          testSubStruct    `json:"struct,omitempty"`
		StructSlice     []testSubStruct  `json:"struct_slice,omitempty"`
		OptInt          *int             `json:"opt_int,omitempty"`
		OptBool         *bool            `json:"opt_bool,omitempty"`
		OptBoolNullable *bool            `json:"opt_bool_nullable"`
		OptString       *string          `json:"opt_string,omitempty"`
		OptStruct       *testSubStruct   `json:"opt_struct,omitempty"`
		OptStructSlice  *[]testSubStruct `json:"opt_struct_slice,omitempty"`
		NotSerializable int              `json:"-"`
		unexported      int              //nolint:unused
	}

	testCases := map[string]testStruct{
		"int=123":        {Int: 123},
		"bool=true":      {Bool: true},
		"string=example": {String: "example"},
		"int_slice[0]=1&int_slice[1]=2&int_slice[2]=3": {IntSlice: []int{1, 2, 3}},
		"struct[int]=789&struct[string]=abc":           {Struct: testSubStruct{Int: 789, String: "abc"}},
		"struct_slice[0][int]=3&struct_slice[0][string]=a&struct_slice[1][int]=2&struct_slice[1][string]=b&struct_slice[2][int]=1&struct_slice[2][string]=c": {
			StructSlice: []testSubStruct{{Int: 3, String: "a"}, {Int: 2, String: "b"}, {Int: 1, String: "c"}},
		},
		"opt_int=456":    {OptInt: func(v int) *int { return &v }(456)},
		"opt_bool=true":  {OptBool: func(v bool) *bool { return &v }(true)},
		"":               {OptBoolNullable: nil},
		"opt_string=def": {OptString: func(v string) *string { return &v }("def")},
		"opt_struct[int]=456&opt_struct[string]=def": {OptStruct: &testSubStruct{Int: 456, String: "def"}},
		"opt_struct_slice[0][int]=123&opt_struct_slice[0][string]=abc&opt_struct_slice[1][int]=456&opt_struct_slice[1][string]=def": {
			OptStructSlice: &([]testSubStruct{{Int: 123, String: "abc"}, {Int: 456, String: "def"}}),
		},
	}

	for k, v := range testCases {
		marshaled, err := MarshalForm(v, nil)
		assert.NoError(t, err)
		encoded, err := url.QueryUnescape(marshaled.Encode())
		assert.NoError(t, err)
		assert.Equal(t, k, encoded)
	}
}

// TestMarshalFormEncoding covers oapi-codegen issue #2604: a property with an
// encoding is serialized by its style and explode, rather than in the
// bracketed default. Each serialization is then read back by BindForm with
// the same encodings, which is the other half, oapi-codegen issue #2676.
func TestMarshalFormEncoding(t *testing.T) {
	type object struct {
		Role string `json:"role"`
		Age  int    `json:"age"`
	}
	type body struct {
		Email    string            `json:"email,omitempty"`
		Topic    []string          `json:"topic,omitempty"`
		OptTopic *[]int            `json:"opt_topic,omitempty"`
		Object   *object           `json:"object,omitempty"`
		Map      map[string]string `json:"map,omitempty"`
		When     *types.Date       `json:"when,omitempty"`
	}
	yes, no := true, false
	topics := body{Email: "jane@example.com", Topic: []string{"news", "a,b c"}}
	date := types.Date{Time: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}

	testCases := []struct {
		name      string
		body      body
		encodings map[string]RequestBodyEncoding
		expected  url.Values
		// bound is what BindForm reads back, where that is not the body
		// which was sent: a delimited array splits an element which holds
		// its delimiter.
		bound *body
		// unbound marks a serialization which BindForm does not read back
		// yet. Styled objects are the rest of oapi-codegen issue #2676.
		unbound bool
	}{
		{
			name:     "no encoding keeps indexed keys",
			body:     topics,
			expected: url.Values{"email": {"jane@example.com"}, "topic[0]": {"news"}, "topic[1]": {"a,b c"}},
		},
		{
			name:      "encoding without style or explode keeps indexed keys",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Required: &yes}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic[0]": {"news"}, "topic[1]": {"a,b c"}},
		},
		{
			name:      "form explode repeats the key",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "form", Explode: &yes}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news", "a,b c"}},
		},
		{
			name:      "form explodes by default",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "form"}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news", "a,b c"}},
		},
		{
			name:      "explode alone implies form",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Explode: &yes}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news", "a,b c"}},
		},
		{
			name:      "form without explode joins with commas",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "form", Explode: &no}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news,a,b c"}},
			bound:     &body{Email: "jane@example.com", Topic: []string{"news", "a", "b c"}},
		},
		{
			name:      "spaceDelimited does not explode by default",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "spaceDelimited"}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news a,b c"}},
			bound:     &body{Email: "jane@example.com", Topic: []string{"news", "a,b", "c"}},
		},
		{
			name:      "pipeDelimited",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "pipeDelimited", Explode: &no}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news|a,b c"}},
		},
		{
			name:      "pipeDelimited explode repeats the key",
			body:      topics,
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "pipeDelimited", Explode: &yes}},
			expected:  url.Values{"email": {"jane@example.com"}, "topic": {"news", "a,b c"}},
		},
		{
			name:      "deepObject is the bracketed default",
			body:      body{Topic: []string{"news"}, Object: &object{Role: "admin", Age: 3}},
			encodings: map[string]RequestBodyEncoding{"topic": {Style: "deepObject", Explode: &yes}, "object": {Style: "deepObject", Explode: &yes}},
			expected:  url.Values{"topic[0]": {"news"}, "object[role]": {"admin"}, "object[age]": {"3"}},
		},
		{
			name:      "optional array",
			body:      body{OptTopic: &[]int{1, 2}},
			encodings: map[string]RequestBodyEncoding{"opt_topic": {Style: "form", Explode: &yes}},
			expected:  url.Values{"opt_topic": {"1", "2"}},
		},
		{
			name:      "primitive",
			body:      body{Email: "jane@example.com", When: &date},
			encodings: map[string]RequestBodyEncoding{"email": {Style: "form", Explode: &yes}, "when": {Style: "form"}},
			expected:  url.Values{"email": {"jane@example.com"}, "when": {"2026-11-20"}},
		},
		{
			name:      "exploded object contributes its properties",
			body:      body{Object: &object{Role: "admin", Age: 3}, Map: map[string]string{"k": "v"}},
			encodings: map[string]RequestBodyEncoding{"object": {Style: "form", Explode: &yes}, "map": {Style: "form"}},
			expected:  url.Values{"role": {"admin"}, "age": {"3"}, "k": {"v"}},
			unbound:   true,
		},
		{
			name:      "object without explode",
			body:      body{Object: &object{Role: "admin", Age: 3}, Map: map[string]string{"k": "v"}},
			encodings: map[string]RequestBodyEncoding{"object": {Style: "form", Explode: &no}, "map": {Style: "form", Explode: &no}},
			expected:  url.Values{"object": {"age,3,role,admin"}, "map": {"k,v"}},
			unbound:   true,
		},
		{
			name:      "json content type",
			body:      body{Topic: []string{"news"}, Object: &object{Role: "admin", Age: 3}},
			encodings: map[string]RequestBodyEncoding{"object": {ContentType: "application/json"}},
			expected:  url.Values{"topic[0]": {"news"}, "object": {`{"role":"admin","age":3}`}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			marshaled, err := MarshalForm(tc.body, tc.encodings)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, marshaled)

			if tc.unbound {
				return
			}
			parsed, err := url.ParseQuery(marshaled.Encode())
			require.NoError(t, err)
			want := tc.body
			if tc.bound != nil {
				want = *tc.bound
			}
			var got body
			require.NoError(t, BindForm(&got, parsed, nil, tc.encodings))
			assert.Equal(t, want, got)
		})
	}

	t.Run("wire format", func(t *testing.T) {
		marshaled, err := MarshalForm(topics, map[string]RequestBodyEncoding{"topic": {Style: "form", Explode: &yes}})
		require.NoError(t, err)
		assert.Equal(t, "email=jane%40example.com&topic=news&topic=a%2Cb+c", marshaled.Encode())

		// What we send is what BindForm reads back.
		var bound body
		require.NoError(t, BindForm(&bound, marshaled, nil, nil))
		assert.Equal(t, topics, bound)
	})

	t.Run("errors", func(t *testing.T) {
		_, err := MarshalForm(topics, map[string]RequestBodyEncoding{"topic": {Style: "matrix"}})
		assert.ErrorContains(t, err, "unsupported style 'matrix'")

		_, err = MarshalForm(topics, map[string]RequestBodyEncoding{"topic": {ContentType: "text/csv"}})
		assert.ErrorContains(t, err, "unsupported encoding")

		type nested struct {
			Objects []object `json:"objects"`
		}
		_, err = MarshalForm(nested{Objects: []object{{}}}, map[string]RequestBodyEncoding{"objects": {Style: "form"}})
		assert.Error(t, err)
	})
}

type fileData struct {
	field    string
	filename string
	content  []byte
}

func makeMultipartFilesForm(files []fileData) (*multipart.Form, error) {
	var buffer bytes.Buffer
	mw := multipart.NewWriter(&buffer)
	for _, file := range files {
		w, err := mw.CreateFormFile(file.field, file.filename)
		if err != nil {
			return nil, err
		}
		_, err = w.Write(file.content)
		if err != nil {
			return nil, err
		}
	}
	err := mw.Close()
	if err != nil {
		return nil, err
	}
	mr := multipart.NewReader(&buffer, mw.Boundary())
	return mr.ReadForm(1024)
}

// TestFormTagPreferredOverJSONTag covers issue #128: form encoding keys on
// the `form` struct tag when present — for field names, `-` skips and
// `,omitempty` — falling back to the `json` tag for structs that only carry
// json tags.
func TestFormTagPreferredOverJSONTag(t *testing.T) {
	type testSubStruct struct {
		Value string `json:"json_value" form:"form_value"`
	}
	type testStruct struct {
		// Divergent names: the form name must win on the wire.
		Renamed string `json:"json_name" form:"form_name"`
		// omitempty only on the form tag: zero value is omitted even
		// though the json tag would keep it.
		FormOmit string `json:"keep" form:"form_omit,omitempty"`
		// omitempty only on the json tag: the form tag wins, so the zero
		// value is NOT omitted.
		JSONOmit string `json:"json_omit,omitempty" form:"form_keep"`
		// Skipped for form encoding only.
		FormSkipped string `json:"json_visible" form:"-"`
		// No form tag: json tag remains authoritative.
		Fallback string `json:"fallback_name,omitempty"`
		// Nested structs resolve their fields the same way.
		Nested testSubStruct `form:"nested,omitempty"`
	}

	src := testStruct{
		Renamed:     "a",
		FormSkipped: "hidden",
		Fallback:    "b",
		Nested:      testSubStruct{Value: "c"},
	}

	marshaled, err := MarshalForm(src, nil)
	require.NoError(t, err)
	encoded, err := url.QueryUnescape(marshaled.Encode())
	require.NoError(t, err)
	assert.Equal(t, "fallback_name=b&form_keep=&form_name=a&nested[form_value]=c", encoded)

	// Binding uses the same tag resolution, so the marshaled form
	// round-trips (minus the form-skipped field).
	var dst testStruct
	require.NoError(t, BindForm(&dst, marshaled, nil, nil))
	want := src
	want.FormSkipped = ""
	assert.Equal(t, want, dst)
}

// TestBindFormUnclosedBracket covers runtime issue #202: a form key whose
// bracket is never closed is not one of the keys BindForm reads, and used to
// panic where it was cut at the missing bracket.
func TestBindFormUnclosedBracket(t *testing.T) {
	type object struct {
		Role                 string            `json:"role"`
		AdditionalProperties map[string]string `json:"-"`
	}
	type body struct {
		Topics []string       `json:"topics"`
		Object object         `json:"object"`
		Counts map[string]int `json:"counts"`
		Files  []types.File   `json:"files"`
	}

	t.Run("values", func(t *testing.T) {
		var got body
		require.NoError(t, BindForm(&got, url.Values{
			"topics[":   {"a"},
			"topics[0":  {"a"},
			"object[":   {"a"},
			"object[k":  {"a"},
			"counts[":   {"1"},
			"topics[0]": {"news"},
		}, nil, nil))
		assert.Equal(t, body{Topics: []string{"news"}}, got)
	})

	t.Run("files", func(t *testing.T) {
		form, err := makeMultipartFilesForm([]fileData{
			{field: "files[", filename: "a.txt", content: []byte("a")},
			{field: "object[", filename: "b.txt", content: []byte("b")},
		})
		require.NoError(t, err)
		var got body
		require.NoError(t, BindForm(&got, form.Value, form.File, nil))
		assert.Equal(t, body{}, got)
	})
}

// TestBindFormAdditionalPropertyFile covers a file sent under a key which the
// object does not declare. It used to panic, storing a pointer in the map.
func TestBindFormAdditionalPropertyFile(t *testing.T) {
	type object struct {
		AdditionalProperties map[string]types.File `json:"-"`
	}
	var got struct {
		Object object `json:"object"`
	}
	form, err := makeMultipartFilesForm([]fileData{{field: "object[extra]", filename: "a.txt", content: []byte("abc")}})
	require.NoError(t, err)
	require.NoError(t, BindForm(&got, form.Value, form.File, nil))

	require.Contains(t, got.Object.AdditionalProperties, "extra")
	file := got.Object.AdditionalProperties["extra"]
	assert.Equal(t, "a.txt", file.Filename())
}

// TestBindFormAny covers runtime issue #202: a property with no type of its
// own is bound as BindStringToObject binds an `any`, whatever that is, and
// used to panic. An absent one is left alone.
func TestBindFormAny(t *testing.T) {
	type body struct {
		Any any `json:"any"`
	}

	var want any
	wantErr := BindStringToObject("x", &want)

	var got body
	err := BindForm(&got, url.Values{"any": {"x"}}, nil, nil)
	if wantErr != nil {
		assert.EqualError(t, err, wantErr.Error())
	} else {
		require.NoError(t, err)
	}
	assert.Equal(t, want, got.Any)

	got = body{}
	require.NoError(t, BindForm(&got, url.Values{"other": {"x"}}, nil, nil))
	assert.Nil(t, got.Any)

	// A destination which the caller supplies behind the interface is bound
	// as what it is.
	var count int
	got = body{Any: &count}
	require.NoError(t, BindForm(&got, url.Values{"any": {"5"}}, nil, nil))
	assert.Equal(t, 5, count)
}

// TestMarshalFormValues covers runtime issue #202 for the default, bracketed
// serialization: what MarshalForm writes for the kinds of property which it
// used to drop, mangle or panic on, and that BindForm reads each one back.
func TestMarshalFormValues(t *testing.T) {
	type object struct {
		Role                 string         `json:"role"`
		AdditionalProperties map[string]int `json:"-"`
	}
	type body struct {
		Day      *types.Date                   `json:"day,omitempty"`
		Days     []types.Date                  `json:"days,omitempty"`
		At       *time.Time                    `json:"at,omitempty"`
		Since    map[string]types.Date         `json:"since,omitempty"`
		Counts   map[string]int                `json:"counts,omitempty"`
		Labels   map[int]string                `json:"labels,omitempty"`
		Object   *object                       `json:"object,omitempty"`
		Note     nullable.Nullable[string]     `json:"note,omitempty"`
		NullDays nullable.Nullable[[]int]      `json:"null_days,omitempty"`
		NullObj  nullable.Nullable[object]     `json:"null_obj,omitempty"`
		Any      any                           `json:"any,omitempty"`
		Bytes    []byte                        `json:"bytes,omitempty"`
		NullDay  nullable.Nullable[types.Date] `json:"null_day,omitempty"`
	}
	day := types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}
	at := time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)

	testCases := []struct {
		name     string
		body     body
		expected url.Values
		// bound is what BindForm reads back, where that is not the body
		// which was sent.
		bound *body
	}{
		{
			name:     "date",
			body:     body{Day: &day},
			expected: url.Values{"day": {"2026-12-02"}},
		},
		{
			name:     "array of dates",
			body:     body{Days: []types.Date{day, day}},
			expected: url.Values{"days[0]": {"2026-12-02"}, "days[1]": {"2026-12-02"}},
		},
		{
			name:     "date-time",
			body:     body{At: &at},
			expected: url.Values{"at": {"2026-12-02T10:30:00Z"}},
		},
		{
			name:     "map",
			body:     body{Counts: map[string]int{"a": 1, "b": 2}, Labels: map[int]string{7: "seven"}},
			expected: url.Values{"counts[a]": {"1"}, "counts[b]": {"2"}, "labels[7]": {"seven"}},
		},
		{
			name:     "map of dates",
			body:     body{Since: map[string]types.Date{"a": day}},
			expected: url.Values{"since[a]": {"2026-12-02"}},
		},
		{
			name:     "object with additional properties",
			body:     body{Object: &object{Role: "admin", AdditionalProperties: map[string]int{"age": 3}}},
			expected: url.Values{"object[role]": {"admin"}, "object[age]": {"3"}},
		},
		{
			name:     "nullable value",
			body:     body{Note: nullable.NewNullableWithValue("x"), NullDay: nullable.NewNullableWithValue(day)},
			expected: url.Values{"note": {"x"}, "null_day": {"2026-12-02"}},
		},
		{
			name:     "nullable array",
			body:     body{NullDays: nullable.NewNullableWithValue([]int{1, 2})},
			expected: url.Values{"null_days[0]": {"1"}, "null_days[1]": {"2"}},
		},
		{
			name:     "nullable object",
			body:     body{NullObj: nullable.NewNullableWithValue(object{Role: "admin"})},
			expected: url.Values{"null_obj[role]": {"admin"}},
		},
		{
			// A form has no way to say null, so a null property is not
			// sent, and reads back as unspecified.
			name:     "null",
			body:     body{Note: nullable.NewNullNullable[string](), NullDays: nullable.NewNullNullable[[]int]()},
			expected: url.Values{},
			bound:    &body{},
		},
		{
			// A byte slice is an array of integers to the form code, which
			// has no format to tell it otherwise.
			name:     "bytes",
			body:     body{Bytes: []byte("hi")},
			expected: url.Values{"bytes[0]": {"104"}, "bytes[1]": {"105"}},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			marshaled, err := MarshalForm(tc.body, nil)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, marshaled)

			parsed, err := url.ParseQuery(marshaled.Encode())
			require.NoError(t, err)
			want := tc.body
			if tc.bound != nil {
				want = *tc.bound
			}
			var got body
			require.NoError(t, BindForm(&got, parsed, nil, nil))
			assert.Equal(t, want, got)
		})
	}

	// An `any` which holds a value is written as that value, and what it
	// reads back as is up to TestBindFormAny. One which holds nothing is not
	// written, and used to panic.
	t.Run("any", func(t *testing.T) {
		marshaled, err := MarshalForm(body{Any: 5}, nil)
		require.NoError(t, err)
		assert.Equal(t, url.Values{"any": {"5"}}, marshaled)

		marshaled, err = MarshalForm(struct {
			Any any `json:"any"`
		}{}, nil)
		require.NoError(t, err)
		assert.Empty(t, marshaled)
	})

	// With a style a byte slice is an array of integers too. It used to
	// panic, or be written as a UUID when it happened to hold 16 bytes.
	t.Run("styled bytes", func(t *testing.T) {
		for _, bytes := range [][]byte{[]byte("hi"), []byte("0123456789abcdef")} {
			encodings := map[string]RequestBodyEncoding{"bytes": {Style: "form"}}
			marshaled, err := MarshalForm(body{Bytes: bytes}, encodings)
			require.NoError(t, err)
			require.Len(t, marshaled["bytes"], len(bytes))

			var got body
			require.NoError(t, BindForm(&got, marshaled, nil, encodings))
			assert.Equal(t, bytes, got.Bytes)
		}
	})
}

// textPoint is a struct which serializes itself as text, and also has fields
// which MarshalForm could walk.
type textPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func (p textPoint) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "%d;%d", p.X, p.Y), nil
}

func (p *textPoint) UnmarshalText(text []byte) error {
	_, err := fmt.Sscanf(string(text), "%d;%d", &p.X, &p.Y)
	return err
}

// TestMarshalFormIgnoresTextMarshaler: a type which marshals itself as text
// is written as that text, and the setting restores the layout it had before
// runtime issue #202, as the array or object it is made of. BindForm reads
// either without a setting.
func TestMarshalFormIgnoresTextMarshaler(t *testing.T) {
	type body struct {
		IP    net.IP      `json:"ip,omitempty"`
		Point *textPoint  `json:"point,omitempty"`
		Addr  *netip.Addr `json:"addr,omitempty"`
		Day   *types.Date `json:"day,omitempty"`
		At    *time.Time  `json:"at,omitempty"`
		ID    *types.UUID `json:"id,omitempty"`
	}
	addr := netip.MustParseAddr("192.0.2.1")
	day := types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}
	at := time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)
	id := types.UUID{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}

	testCases := []struct {
		name string
		body body
		// text is what MarshalForm writes by default, and parts what it
		// writes when it does not ask the type for its text.
		text  url.Values
		parts url.Values
		// unread marks a type which has no parts to write, so that with the
		// setting it is not sent at all.
		unread bool
	}{
		{
			name:  "slice",
			body:  body{IP: net.IP{192, 0, 2, 1}},
			text:  url.Values{"ip": {"192.0.2.1"}},
			parts: url.Values{"ip[0]": {"192"}, "ip[1]": {"0"}, "ip[2]": {"2"}, "ip[3]": {"1"}},
		},
		{
			name:  "struct with fields",
			body:  body{Point: &textPoint{X: 3, Y: -8}},
			text:  url.Values{"point": {"3;-8"}},
			parts: url.Values{"point[x]": {"3"}, "point[y]": {"-8"}},
		},
		{
			name:   "struct without fields",
			body:   body{Addr: &addr},
			text:   url.Values{"addr": {"192.0.2.1"}},
			parts:  url.Values{},
			unread: true,
		},
		{
			// Times, dates and UUIDs are not affected by the setting.
			name:  "known types",
			body:  body{Day: &day, At: &at, ID: &id},
			text:  url.Values{"day": {"2026-12-02"}, "at": {"2026-12-02T10:30:00Z"}, "id": {id.String()}},
			parts: url.Values{"day": {"2026-12-02"}, "at": {"2026-12-02T10:30:00Z"}, "id": {id.String()}},
		},
	}

	roundTrip := func(t *testing.T, sent body, expected url.Values, want body) {
		t.Helper()
		marshaled, err := MarshalForm(sent, nil)
		require.NoError(t, err)
		assert.Equal(t, expected, marshaled)

		parsed, err := url.ParseQuery(marshaled.Encode())
		require.NoError(t, err)
		var got body
		require.NoError(t, BindForm(&got, parsed, nil, nil))
		// net.IP holds an address in 4 bytes or in 16, so compare its text.
		assert.Equal(t, want.IP.String(), got.IP.String())
		want.IP, got.IP = nil, nil
		assert.Equal(t, want, got)
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("default", func(t *testing.T) {
				roundTrip(t, tc.body, tc.text, tc.body)
			})
			t.Run("ignoring TextMarshaler", func(t *testing.T) {
				MarshalFormIgnoresTextMarshaler = true
				t.Cleanup(func() { MarshalFormIgnoresTextMarshaler = false })

				want := tc.body
				if tc.unread {
					want = body{}
				}
				roundTrip(t, tc.body, tc.parts, want)
			})
		})
	}

	// A property with a style is written as text either way, as it has been
	// since styles were honored.
	t.Run("styled", func(t *testing.T) {
		MarshalFormIgnoresTextMarshaler = true
		t.Cleanup(func() { MarshalFormIgnoresTextMarshaler = false })

		marshaled, err := MarshalForm(body{IP: net.IP{192, 0, 2, 1}}, map[string]RequestBodyEncoding{"ip": {Style: "form"}})
		require.NoError(t, err)
		assert.Equal(t, url.Values{"ip": {"192.0.2.1"}}, marshaled)
	})
}

// TestBindFormArrayBounds: what a form can make BindForm allocate for an
// array is bounded by what it sends. An index names a position, and an array
// is as long as its highest index says, so indexes may not skip any.
func TestBindFormArrayBounds(t *testing.T) {
	type item struct {
		Name string `json:"name"`
	}
	type body struct {
		Topics []string                    `json:"topics"`
		Items  *[]item                     `json:"items,omitempty"`
		Tags   nullable.Nullable[[]string] `json:"tags,omitempty"`
		Files  []types.File                `json:"files"`
	}
	bind := func(t *testing.T, query string, encodings map[string]RequestBodyEncoding) (body, error) {
		t.Helper()
		form, err := url.ParseQuery(query)
		require.NoError(t, err)
		var got body
		return got, BindForm(&got, form, nil, encodings)
	}

	t.Run("gaps", func(t *testing.T) {
		for query, missing := range map[string]string{
			"topics[1]=a":                         "'topics' has no element at index 0",
			"topics[0]=a&topics[2]=c":             "'topics' has no element at index 1",
			"topics[0]=a&topics[1]=b&topics[9]=j": "'topics' has no element at index 2",
			// A single key can't ask for an array of any length.
			"topics[1099511627776]=a":           "'topics' has no element at index 0",
			"items[0][name]=a&items[2][name]=c": "'items' has no element at index 1",
			"tags[1]=a":                         "'tags' has no element at index 0",
			"topics[0]=a&topics[2]=c&topics=d":  "'topics' has no element at index 1",
		} {
			_, err := bind(t, query, nil)
			assert.ErrorContains(t, err, missing, query)
		}

		form, err := makeMultipartFilesForm([]fileData{{field: "files[1]", filename: "a.txt", content: []byte("a")}})
		require.NoError(t, err)
		var got body
		assert.ErrorContains(t, BindForm(&got, form.Value, form.File, nil), "'files' has no element at index 0")

		// The same holds for a property with an encoding, which falls back to
		// indexed keys when its plain key is absent.
		no := false
		_, err = bind(t, "topics[0]=a&topics[2]=c", map[string]RequestBodyEncoding{"topics": {Style: "form", Explode: &no}})
		assert.ErrorContains(t, err, "'topics' has no element at index 1")
	})

	// BindFormAllowsArrayGaps takes the highest index at its word, as BindForm
	// did before it refused a gap, and leaves what the form does not name at
	// its zero value.
	t.Run("gaps allowed", func(t *testing.T) {
		BindFormAllowsArrayGaps = true
		t.Cleanup(func() { BindFormAllowsArrayGaps = false })

		got, err := bind(t, "topics[0]=a&topics[2]=c&topics=d&items[1][name]=b&tags[1]=a", nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "", "c", "d"}, got.Topics)
		assert.Equal(t, &[]item{{}, {"b"}}, got.Items)
		assert.Equal(t, nullable.NewNullableWithValue([]string{"", "a"}), got.Tags)

		form, err := makeMultipartFilesForm([]fileData{{field: "files[1]", filename: "a.txt", content: []byte("a")}})
		require.NoError(t, err)
		var files body
		require.NoError(t, BindForm(&files, form.Value, form.File, nil))
		require.Len(t, files.Files, 2)
		assert.Equal(t, "a.txt", files.Files[1].Filename())

		no := false
		got, err = bind(t, "topics[0]=a&topics[2]=c", map[string]RequestBodyEncoding{"topics": {Style: "form", Explode: &no}})
		require.NoError(t, err)
		assert.Equal(t, []string{"a", "", "c"}, got.Topics)

		// A form without a gap binds as it does by default.
		got, err = bind(t, "items[2][name]=c&items[0][name]=a&items[1][name]=b", nil)
		require.NoError(t, err)
		assert.Equal(t, &[]item{{"a"}, {"b"}, {"c"}}, got.Items)
	})

	// Only an index written the way MarshalForm writes one names an element,
	// with or without gaps.
	t.Run("keys which are not indexes", func(t *testing.T) {
		const query = "topics[0]=a&topics[-1]=b&topics[01]=c&topics[%2B1]=d&topics[x]=e&topics[1.0]=f"
		got, err := bind(t, query, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"a"}, got.Topics)

		BindFormAllowsArrayGaps = true
		t.Cleanup(func() { BindFormAllowsArrayGaps = false })
		got, err = bind(t, query, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"a"}, got.Topics)
	})

	t.Run("in any order", func(t *testing.T) {
		got, err := bind(t, "items[2][name]=c&items[0][name]=a&items[1][name]=b", nil)
		require.NoError(t, err)
		assert.Equal(t, &[]item{{"a"}, {"b"}, {"c"}}, got.Items)
	})
}

// TestBindFormScalesWithRequest: binding takes time in proportion to the size
// of the form. Each nested array, map or set of additional properties used to
// be found by looking through every key of the form, so an array of objects
// which hold one took time in proportion to the square of it: seconds for a
// megabyte, where this is milliseconds. The deadline is far from both.
func TestBindFormScalesWithRequest(t *testing.T) {
	type object struct {
		Name                 string            `json:"name"`
		AdditionalProperties map[string]string `json:"-"`
	}
	type item struct {
		Tags   []string       `json:"tags"`
		Counts map[string]int `json:"counts"`
		Object object         `json:"object"`
	}
	type body struct {
		Items []item `json:"items"`
		// One additional property with many keys under it used to be bound
		// once for each of them.
		Object struct {
			AdditionalProperties map[string][]string `json:"-"`
		} `json:"object"`
	}

	const n = 50000
	form := url.Values{}
	for i := range n {
		form.Set(fmt.Sprintf("items[%d][tags][0]", i), "a")
		form.Set(fmt.Sprintf("items[%d][counts][k]", i), "1")
		form.Set(fmt.Sprintf("items[%d][object][extra]", i), "b")
		form.Set(fmt.Sprintf("object[extra][%d]", i), "c")
	}

	var got body
	start := time.Now()
	require.NoError(t, BindForm(&got, form, nil, nil))
	assert.Less(t, time.Since(start), 10*time.Second)

	require.Len(t, got.Items, n)
	last := item{
		Tags:   []string{"a"},
		Counts: map[string]int{"k": 1},
		Object: object{AdditionalProperties: map[string]string{"extra": "b"}},
	}
	assert.Equal(t, last, got.Items[0])
	assert.Equal(t, last, got.Items[n-1])
	assert.Len(t, got.Object.AdditionalProperties["extra"], n)
}
