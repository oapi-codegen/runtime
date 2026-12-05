package runtime

import (
	"bytes"
	"mime/multipart"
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
	// delimiter separates the elements of an array which the encoding
	// writes as a single value, and is empty for one which it does not.
	delimiter string
}

// formEncodingRows is every one of them: each style with explode unset, on
// and off, the entry which sets neither, and a JSON content type. They are the
// rows of the bind half of oapi-codegen issue #2676, in the tests below.
func formEncodingRows() []formEncodingRow {
	yes, no := true, false
	return []formEncodingRow{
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
	// Tags is the same array behind a nullable wrapper.
	type body struct {
		Topics []string                    `form:"topics" json:"renamedTopics"`
		Counts *[]int                      `json:"counts,omitempty"`
		Tags   nullable.Nullable[[]string] `json:"tags,omitempty"`
	}

	// The elements hold characters which form encoding escapes, and none
	// which a style delimits by.
	sent := body{Topics: []string{"a+b", "7%off", "x&y=z"}, Counts: &[]int{3, 0, -8}}
	counts := []string{"3", "0", "-8"}
	want := sent
	want.Tags = nullable.NewNullableWithValue(sent.Topics)

	// MarshalForm's default, which is also what clients generated before
	// encodings were honored send for every property.
	indexed, err := MarshalForm(sent, nil)
	require.NoError(t, err)

	// bind reads a body from values which have been over the wire.
	// MarshalForm can't write a nullable property yet (runtime issue #202),
	// so tags arrives as a copy of whatever was written for topics.
	bind := func(t *testing.T, values url.Values, encodings map[string]RequestBodyEncoding) (body, error) {
		t.Helper()
		parsed, err := url.ParseQuery(values.Encode())
		require.NoError(t, err)
		for key, value := range parsed {
			if suffix, ok := strings.CutPrefix(key, "topics"); ok {
				parsed["tags"+suffix] = value
			}
		}
		var got body
		return got, BindForm(&got, parsed, nil, encodings)
	}

	for _, row := range formEncodingRows() {
		encodings := map[string]RequestBodyEncoding{"topics": row.encoding, "counts": row.encoding, "tags": row.encoding}
		t.Run(row.name, func(t *testing.T) {
			declared, err := MarshalForm(sent, encodings)
			require.NoError(t, err)

			columns := []struct {
				name   string
				values url.Values
			}{
				{"as declared", declared},
				{"indexed keys", indexed},
				{"bracketed keys", url.Values{"topics[]": sent.Topics, "counts[]": counts}},
			}
			if row.encoding.ContentType == "" {
				// A JSON value can't be spread over several keys. Every other
				// encoding reads repeated keys, as BindForm does without one,
				// even where the array should have been a single value.
				columns = append(columns, struct {
					name   string
					values url.Values
				}{"repeated keys", url.Values{"topics": sent.Topics, "counts": counts}})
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
				values, err := MarshalForm(body{Topics: elements}, encodings)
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
				values, err := MarshalForm(body{Topics: []string{}, Counts: &[]int{}}, encodings)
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

// TestBindFormEncodedScalars: a property which is a single value is that
// value under every encoding (the rows), whatever its type and whether it is
// required, optional or nullable (the columns). A style only says how an
// array or an object is laid out.
func TestBindFormEncodedScalars(t *testing.T) {
	type body struct {
		Label   string                        `json:"label,omitempty"`
		Count   *int                          `json:"count,omitempty"`
		Day     types.Date                    `json:"day,omitempty"`
		OptDay  *types.Date                   `json:"opt_day,omitempty"`
		ID      types.UUID                    `json:"id,omitempty"`
		Note    nullable.Nullable[string]     `json:"note,omitempty"`
		NullDay nullable.Nullable[types.Date] `json:"null_day,omitempty"`
	}
	count := -8
	day := types.Date{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)}
	id := types.UUID{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}

	columns := []struct {
		name string
		key  string
		// value is the property as a form value, and json as the JSON an
		// application/json encoding carries in its place.
		value string
		json  string
		want  body
	}{
		{"string", "label", "a+b 7%, c|d", `"a+b 7%, c|d"`, body{Label: "a+b 7%, c|d"}},
		{"optional integer", "count", "-8", `-8`, body{Count: &count}},
		{"date", "day", "2026-12-02", `"2026-12-02"`, body{Day: day}},
		{"optional date", "opt_day", "2026-12-02", `"2026-12-02"`, body{OptDay: &day}},
		{"uuid", "id", id.String(), `"` + id.String() + `"`, body{ID: id}},
		{"nullable string", "note", "x&y=z", `"x&y=z"`, body{Note: nullable.NewNullableWithValue("x&y=z")}},
		{"nullable date", "null_day", "2026-12-02", `"2026-12-02"`, body{NullDay: nullable.NewNullableWithValue(day)}},
	}

	for _, row := range formEncodingRows() {
		t.Run(row.name, func(t *testing.T) {
			for _, column := range columns {
				t.Run(column.name, func(t *testing.T) {
					value := column.value
					if row.encoding.ContentType != "" {
						value = column.json
					}
					parsed, err := url.ParseQuery(url.Values{column.key: {value}}.Encode())
					require.NoError(t, err)

					var got body
					require.NoError(t, BindForm(&got, parsed, nil, map[string]RequestBodyEncoding{column.key: row.encoding}))
					assert.Equal(t, column.want, got)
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

func TestBindURLFormUnclosedBracketKey(t *testing.T) {
	var body struct {
		Topic []string `json:"topic"`
		Obj   struct {
			AdditionalProperties map[string]string `json:"-"`
		} `json:"obj"`
	}
	form := url.Values{
		"topic[":    {"x"},
		"topic[0]":  {"a"},
		"obj[":      {"y"},
		"obj[name]": {"b"},
	}
	require.NoError(t, BindForm(&body, form, nil, nil))
	assert.Equal(t, []string{"a"}, body.Topic)
	assert.Equal(t, map[string]string{"name": "b"}, body.Obj.AdditionalProperties)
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
