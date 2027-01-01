// Copyright 2019 DeepMap, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
package runtime

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/oapi-codegen/runtime/types"
)

// TestBindStyledParameter_ByteSlice tests that BindStyledParameterWithOptions
// correctly handles *[]byte destinations by base64-decoding the parameter value,
// rather than treating []byte as a generic slice and splitting on commas.
// See: https://github.com/oapi-codegen/runtime/issues/97
func TestBindStyledParameter_ByteSlice(t *testing.T) {
	expected := []byte("test")

	tests := []struct {
		name    string
		style   string
		explode bool
		value   string
	}{
		{"simple/no-explode", "simple", false, "dGVzdA=="},
		{"simple/explode", "simple", true, "dGVzdA=="},
		{"label/no-explode", "label", false, ".dGVzdA=="},
		{"label/explode", "label", true, ".dGVzdA=="},
		{"matrix/no-explode", "matrix", false, ";data=dGVzdA=="},
		{"matrix/explode", "matrix", true, ";data=dGVzdA=="},
		{"form/no-explode", "form", false, "data=dGVzdA=="},
		{"form/explode", "form", true, "data=dGVzdA=="},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var dest []byte
			err := BindStyledParameterWithOptions(tc.style, "data", tc.value, &dest, BindStyledParameterOptions{
				ParamLocation: ParamLocationUndefined,
				Explode:       tc.explode,
				Required:      true,
				Type:          "string",
				Format:        "byte",
			})
			require.NoError(t, err)
			assert.Equal(t, expected, dest)
		})
	}
}

// TestBindQueryParameter_ByteSlice tests that BindQueryParameter correctly
// handles *[]byte destinations by base64-decoding the query parameter value.
// See: https://github.com/oapi-codegen/runtime/issues/97
func TestBindQueryParameter_ByteSlice(t *testing.T) {
	expected := []byte("test")

	opts := BindQueryParameterOptions{Type: "string", Format: "byte"}

	t.Run("form/explode/required", func(t *testing.T) {
		var dest []byte
		queryParams := url.Values{"data": {"dGVzdA=="}}
		err := BindQueryParameterWithOptions("form", true, true, "data", queryParams, &dest, opts)
		require.NoError(t, err)
		assert.Equal(t, expected, dest)
	})

	t.Run("form/no-explode/required", func(t *testing.T) {
		var dest []byte
		queryParams := url.Values{"data": {"dGVzdA=="}}
		err := BindQueryParameterWithOptions("form", false, true, "data", queryParams, &dest, opts)
		require.NoError(t, err)
		assert.Equal(t, expected, dest)
	})

	t.Run("form/explode/optional/present", func(t *testing.T) {
		var dest *[]byte
		queryParams := url.Values{"data": {"dGVzdA=="}}
		err := BindQueryParameterWithOptions("form", true, false, "data", queryParams, &dest, opts)
		require.NoError(t, err)
		require.NotNil(t, dest)
		assert.Equal(t, expected, *dest)
	})

	t.Run("form/explode/optional/absent", func(t *testing.T) {
		var dest *[]byte
		queryParams := url.Values{}
		err := BindQueryParameterWithOptions("form", true, false, "data", queryParams, &dest, opts)
		require.NoError(t, err)
		assert.Nil(t, dest)
	})

	t.Run("form/explode/optional/empty", func(t *testing.T) {
		var dest []byte
		queryParams := url.Values{"data": {""}}
		err := BindQueryParameterWithOptions("form", true, false, "data", queryParams, &dest, opts)
		require.NoError(t, err)
		assert.Equal(t, []byte{}, dest)
	})
}

// MockBinder is just an independent version of Binder that has the Bind implemented
type MockBinder struct {
	time.Time
}

func (d *MockBinder) Bind(src string) error {
	// Don't fail on empty string.
	if src == "" {
		return nil
	}
	parsedTime, err := time.Parse(types.DateFormat, src)
	if err != nil {
		return fmt.Errorf("error parsing '%s' as date: %s", src, err)
	}
	d.Time = parsedTime
	return nil
}

func (d MockBinder) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.Format(types.DateFormat))
}

func (d *MockBinder) UnmarshalJSON(data []byte) error {
	var dateStr string
	err := json.Unmarshal(data, &dateStr)
	if err != nil {
		return err
	}
	parsed, err := time.Parse(types.DateFormat, dateStr)
	if err != nil {
		return err
	}
	d.Time = parsed
	return nil
}

// EmbeddedMockBinder has an embedded MockBinder and so keeps the Binder Method from MockBinder.
type EmbeddedMockBinder struct {
	MockBinder
}

// AnotherMockBinder is an entirely new type we have to create a bind method with it to implement Binder as well.
type AnotherMockBinder MockBinder

func (b *AnotherMockBinder) Bind(src string) error {
	// Don't fail on empty string.
	if src == "" {
		return nil
	}
	parsedTime, err := time.Parse(types.DateFormat, src)
	if err != nil {
		return fmt.Errorf("error parsing '%s' as date: %s", src, err)
	}
	b.Time = parsedTime
	return nil
}

func TestSplitParameter(t *testing.T) {
	// Please see the parameter serialization docs to understand these test
	// cases

	expectedPrimitive := []string{"5"}
	expectedArray := []string{"3", "4", "5"}
	expectedObject := []string{"role", "admin", "firstName", "Alex"}
	expectedExplodedObject := []string{"role=admin", "firstName=Alex"}

	var result []string
	var err error
	//  ------------------------ simple style ---------------------------------
	result, err = splitStyledParameter("simple",
		false,
		false,
		"id",
		"5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("simple",
		false,
		false,
		"id",
		"3,4,5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("simple",
		false,
		true,
		"id",
		"role,admin,firstName,Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedObject, result)

	result, err = splitStyledParameter("simple",
		true,
		false,
		"id",
		"5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("simple",
		true,
		false,
		"id",
		"3,4,5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("simple",
		true,
		true,
		"id",
		"role=admin,firstName=Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedExplodedObject, result)

	//  ------------------------ label style ---------------------------------
	result, err = splitStyledParameter("label",
		false,
		false,
		"id",
		".5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("label",
		false,
		false,
		"id",
		".3,4,5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("label",
		false,
		true,
		"id",
		".role,admin,firstName,Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedObject, result)

	result, err = splitStyledParameter("label",
		true,
		false,
		"id",
		".5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("label",
		true,
		false,
		"id",
		".3.4.5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("label",
		true,
		true,
		"id",
		".role=admin.firstName=Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedExplodedObject, result)

	//  ------------------------ matrix style ---------------------------------
	result, err = splitStyledParameter("matrix",
		false,
		false,
		"id",
		";id=5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("matrix",
		false,
		false,
		"id",
		";id=3,4,5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("matrix",
		false,
		true,
		"id",
		";id=role,admin,firstName,Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedObject, result)

	result, err = splitStyledParameter("matrix",
		true,
		false,
		"id",
		";id=5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("matrix",
		true,
		false,
		"id",
		";id=3;id=4;id=5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("matrix",
		true,
		true,
		"id",
		";role=admin;firstName=Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedExplodedObject, result)

	// ------------------------ form style ---------------------------------
	result, err = splitStyledParameter("form",
		false,
		false,
		"id",
		"id=5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("form",
		false,
		false,
		"id",
		"id=3,4,5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("form",
		false,
		true,
		"id",
		"id=role,admin,firstName,Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedObject, result)

	result, err = splitStyledParameter("form",
		true,
		false,
		"id",
		"id=5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedPrimitive, result)

	result, err = splitStyledParameter("form",
		true,
		false,
		"id",
		"id=3&id=4&id=5")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedArray, result)

	result, err = splitStyledParameter("form",
		true,
		true,
		"id",
		"role=admin&firstName=Alex")
	assert.NoError(t, err)
	assert.EqualValues(t, expectedExplodedObject, result)
}

func TestBindQueryParameter(t *testing.T) {
	t.Run("deepObject", func(t *testing.T) {
		type Object struct {
			Count int `json:"count"`
		}
		type Nested struct {
			Object  Object   `json:"object"`
			Objects []Object `json:"objects"`
		}
		type ID struct {
			FirstName *string     `json:"firstName"`
			LastName  *string     `json:"lastName"`
			Role      string      `json:"role"`
			Birthday  *types.Date `json:"birthday"`
			Married   *MockBinder `json:"married"`
			Nested    Nested      `json:"nested"`
		}

		expectedName := "Alex"
		expectedDeepObject := &ID{
			FirstName: &expectedName,
			Role:      "admin",
			Birthday:  &types.Date{Time: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
			Married:   &MockBinder{time.Date(2020, 2, 2, 0, 0, 0, 0, time.UTC)},
			Nested: Nested{
				Object:  Object{Count: 123},
				Objects: []Object{{Count: 1}, {Count: 2}},
			},
		}

		actual := new(ID)
		paramName := "id"
		queryParams := url.Values{
			"id[firstName]":                 {"Alex"},
			"id[role]":                      {"admin"},
			"foo":                           {"bar"},
			"id[birthday]":                  {"2020-01-01"},
			"id[married]":                   {"2020-02-02"},
			"id[nested][object][count]":     {"123"},
			"id[nested][objects][0][count]": {"1"},
			"id[nested][objects][1][count]": {"2"},
		}

		err := BindQueryParameter("deepObject", true, false, paramName, queryParams, &actual)
		assert.NoError(t, err)
		assert.Equal(t, expectedDeepObject, actual)

		// If we require values, we require errors when they're not present.
		err = BindQueryParameter("deepObject", true, true, "notfound", queryParams, &actual)
		assert.Error(t, err)
	})

	t.Run("deepObject/required-and-optional", func(t *testing.T) {
		type SimpleObj struct {
			Name string `json:"name"`
			Age  int    `json:"age"`
		}

		queryWithParam := url.Values{
			"obj[name]": {"Alice"},
			"obj[age]":  {"30"},
		}
		emptyQuery := url.Values{}
		unrelatedQuery := url.Values{
			"other[name]": {"Bob"},
		}

		t.Run("optional/present binds successfully", func(t *testing.T) {
			var dest SimpleObj
			err := BindQueryParameter("deepObject", true, false, "obj", queryWithParam, &dest)
			require.NoError(t, err)
			assert.Equal(t, SimpleObj{Name: "Alice", Age: 30}, dest)
		})

		t.Run("optional/missing returns no error and does not modify dest", func(t *testing.T) {
			var dest SimpleObj
			err := BindQueryParameter("deepObject", true, false, "obj", emptyQuery, &dest)
			require.NoError(t, err)
			assert.Equal(t, SimpleObj{}, dest, "destination should remain zero-valued")
		})

		t.Run("optional/missing with unrelated params returns no error", func(t *testing.T) {
			var dest SimpleObj
			err := BindQueryParameter("deepObject", true, false, "obj", unrelatedQuery, &dest)
			require.NoError(t, err)
			assert.Equal(t, SimpleObj{}, dest, "destination should remain zero-valued")
		})

		t.Run("optional/missing preserves pre-populated dest", func(t *testing.T) {
			dest := SimpleObj{Name: "PreExisting", Age: 99}
			err := BindQueryParameter("deepObject", true, false, "obj", emptyQuery, &dest)
			require.NoError(t, err)
			assert.Equal(t, SimpleObj{Name: "PreExisting", Age: 99}, dest,
				"destination should not be zeroed out when optional param is absent")
		})

		t.Run("required/present binds successfully", func(t *testing.T) {
			var dest SimpleObj
			err := BindQueryParameter("deepObject", true, true, "obj", queryWithParam, &dest)
			require.NoError(t, err)
			assert.Equal(t, SimpleObj{Name: "Alice", Age: 30}, dest)
		})

		t.Run("required/missing returns error", func(t *testing.T) {
			var dest SimpleObj
			err := BindQueryParameter("deepObject", true, true, "obj", emptyQuery, &dest)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "required")
		})

		t.Run("required/missing with unrelated params returns error", func(t *testing.T) {
			var dest SimpleObj
			err := BindQueryParameter("deepObject", true, true, "obj", unrelatedQuery, &dest)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "required")
		})
	})

	t.Run("form", func(t *testing.T) {
		expected := &MockBinder{Time: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}
		birthday := &MockBinder{}
		queryParams := url.Values{
			"birthday": {"2020-01-01"},
		}
		err := BindQueryParameter("form", true, false, "birthday", queryParams, &birthday)
		assert.NoError(t, err)
		assert.Equal(t, expected, birthday)
	})

	// Regression tests for https://github.com/oapi-codegen/runtime/issues/21
	// types.Date should bind correctly as a query parameter in all configurations.
	t.Run("date_form_explode_required", func(t *testing.T) {
		expectedDate := types.Date{Time: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)}
		var date types.Date
		queryParams := url.Values{
			"date": {"2023-01-01"},
		}
		err := BindQueryParameter("form", true, true, "date", queryParams, &date)
		assert.NoError(t, err)
		assert.Equal(t, expectedDate, date)
	})

	t.Run("date_form_explode_optional", func(t *testing.T) {
		expectedDate := types.Date{Time: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)}
		var date *types.Date
		queryParams := url.Values{
			"date": {"2023-01-01"},
		}
		err := BindQueryParameter("form", true, false, "date", queryParams, &date)
		assert.NoError(t, err)
		require.NotNil(t, date)
		assert.Equal(t, expectedDate, *date)
	})

	t.Run("date_form_explode_optional_missing", func(t *testing.T) {
		var date *types.Date
		queryParams := url.Values{}
		err := BindQueryParameter("form", true, false, "date", queryParams, &date)
		assert.NoError(t, err)
		assert.Nil(t, date)
	})

	// Regression test for https://github.com/oapi-codegen/runtime/issues/134:
	// an absent *required* date (a struct-typed param) must report a
	// RequiredParameterError, not pass silently. The exploded form path
	// previously returned nil here, dropping the required check.
	t.Run("date_form_explode_required_missing", func(t *testing.T) {
		var date types.Date
		queryParams := url.Values{}
		err := BindQueryParameter("form", true, true, "date", queryParams, &date)
		var requiredErr *RequiredParameterError
		assert.ErrorAs(t, err, &requiredErr)
	})

	t.Run("date_form_no_explode_required_missing", func(t *testing.T) {
		var date types.Date
		queryParams := url.Values{}
		err := BindQueryParameter("form", false, true, "date", queryParams, &date)
		var requiredErr *RequiredParameterError
		assert.ErrorAs(t, err, &requiredErr)
	})

	t.Run("date_form_no_explode_required", func(t *testing.T) {
		expectedDate := types.Date{Time: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)}
		var date types.Date
		queryParams := url.Values{
			"date": {"2023-01-01"},
		}
		err := BindQueryParameter("form", false, true, "date", queryParams, &date)
		assert.NoError(t, err)
		assert.Equal(t, expectedDate, date)
	})

	t.Run("date_form_no_explode_optional", func(t *testing.T) {
		expectedDate := types.Date{Time: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)}
		var date *types.Date
		queryParams := url.Values{
			"date": {"2023-01-01"},
		}
		err := BindQueryParameter("form", false, false, "date", queryParams, &date)
		assert.NoError(t, err)
		require.NotNil(t, date)
		assert.Equal(t, expectedDate, *date)
	})

	// types.Duration is a scalar binding target like types.Date: it must
	// bind directly via its Binder implementation rather than being
	// decomposed as a struct of key-value pairs.
	// See https://github.com/oapi-codegen/runtime/issues/66
	t.Run("duration_form_explode_required", func(t *testing.T) {
		var duration types.Duration
		queryParams := url.Values{
			"retry": {"P1DT2H30M"},
		}
		err := BindQueryParameter("form", true, true, "retry", queryParams, &duration)
		assert.NoError(t, err)
		assert.Equal(t, types.Duration{Days: 1, Hours: 2, Minutes: 30}, duration)
	})

	t.Run("duration_form_no_explode_optional", func(t *testing.T) {
		var duration *types.Duration
		queryParams := url.Values{
			"retry": {"PT36H"},
		}
		err := BindQueryParameter("form", false, false, "retry", queryParams, &duration)
		assert.NoError(t, err)
		require.NotNil(t, duration)
		assert.Equal(t, types.Duration{Hours: 36}, *duration)
	})

	// Regression test: primitive string with explode=false should not be
	// split on commas. Per the OpenAPI specification, explode has no effect
	// on primitive types — the value must be bound as-is.
	t.Run("string_form_no_explode_required_with_commas", func(t *testing.T) {
		var scope string
		queryParams := url.Values{
			"scope": {"openid,profile,email"},
		}
		err := BindQueryParameter("form", false, true, "scope", queryParams, &scope)
		assert.NoError(t, err)
		assert.Equal(t, "openid,profile,email", scope)
	})

	t.Run("string_form_no_explode_optional_with_commas", func(t *testing.T) {
		var scope *string
		queryParams := url.Values{
			"scope": {"openid,profile,email"},
		}
		err := BindQueryParameter("form", false, false, "scope", queryParams, &scope)
		assert.NoError(t, err)
		require.NotNil(t, scope)
		assert.Equal(t, "openid,profile,email", *scope)
	})

	// time.Time has the same bug as types.Date for form/no-explode.
	t.Run("time_form_no_explode_required", func(t *testing.T) {
		expectedTime := time.Date(2020, 12, 9, 16, 9, 53, 0, time.UTC)
		var ts time.Time
		queryParams := url.Values{
			"ts": {"2020-12-09T16:09:53Z"},
		}
		err := BindQueryParameter("form", false, true, "ts", queryParams, &ts)
		assert.NoError(t, err)
		assert.Equal(t, expectedTime, ts)
	})

	t.Run("date_in_struct_form_explode", func(t *testing.T) {
		type Params struct {
			Name      string     `json:"name"`
			StartDate types.Date `json:"start_date"`
		}
		queryParams := url.Values{
			"name":       {"test"},
			"start_date": {"2023-06-15"},
		}
		var params Params
		err := BindQueryParameter("form", true, true, "params", queryParams, &params)
		assert.NoError(t, err)
		assert.Equal(t, "test", params.Name)
		assert.Equal(t, types.Date{Time: time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)}, params.StartDate)
	})

	t.Run("date_pointer_in_struct_form_explode", func(t *testing.T) {
		type Params struct {
			Name      string      `json:"name"`
			StartDate *types.Date `json:"start_date"`
		}
		queryParams := url.Values{
			"name":       {"test"},
			"start_date": {"2023-06-15"},
		}
		var params Params
		err := BindQueryParameter("form", true, true, "params", queryParams, &params)
		assert.NoError(t, err)
		assert.Equal(t, "test", params.Name)
		require.NotNil(t, params.StartDate)
		assert.Equal(t, types.Date{Time: time.Date(2023, 6, 15, 0, 0, 0, 0, time.UTC)}, *params.StartDate)
	})

	t.Run("map_form_no_explode_optional", func(t *testing.T) {
		want := map[string]string{
			"foo": "bar",
			"bim": "baz",
		}
		queryParams := url.Values{
			"tags": {"foo,bar,bim,baz"},
		}
		var got map[string]string
		err := BindQueryParameter("form", false, false, "tags", queryParams, &got)
		assert.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, want, got)
	})

	t.Run("optional", func(t *testing.T) {
		queryParams := url.Values{
			"time":   {"2020-12-09T16:09:53+00:00"},
			"number": {"100"},
			"text":   {"loremipsum"},
		}
		// An optional time will be a pointer to a time in a parameter object
		var optionalTime *time.Time
		err := BindQueryParameter("form", true, false, "notfound", queryParams, &optionalTime)
		require.NoError(t, err)
		assert.Nil(t, optionalTime)

		var optionalNumber *int
		err = BindQueryParameter("form", true, false, "notfound", queryParams, &optionalNumber)
		require.NoError(t, err)
		assert.Nil(t, optionalNumber)

		var optionalNonPointerText = ""
		err = BindQueryParameter("form", true, false, "notfound", queryParams, &optionalNonPointerText)
		require.NoError(t, err)
		assert.Zero(t, optionalNonPointerText)

		err = BindQueryParameter("form", true, false, "text", queryParams, &optionalNonPointerText)
		require.NoError(t, err)
		assert.Equal(t, "loremipsum", optionalNonPointerText)

		// If we require values, we require errors when they're not present.
		err = BindQueryParameter("form", true, true, "notfound", queryParams, &optionalTime)
		assert.Error(t, err)
		err = BindQueryParameter("form", true, true, "notfound", queryParams, &optionalNumber)
		assert.Error(t, err)

		var optionalPointerText *string
		err = BindQueryParameter("form", true, false, "notfound", queryParams, &optionalPointerText)
		require.NoError(t, err)
		assert.Zero(t, optionalPointerText)

		err = BindQueryParameter("form", true, false, "text", queryParams, &optionalPointerText)
		require.NoError(t, err)
		require.NotNil(t, optionalPointerText)
		assert.Equal(t, "loremipsum", *optionalPointerText)
	})
}

func TestBindParameterViaAlias(t *testing.T) {
	// We don't need to check every parameter format type here, since the binding
	// code is identical irrespective of parameter type, buy we do want to test
	// a bunch of types.
	type AString string
	type Aint int
	type Afloat float64
	type Atime = time.Time
	type Adate = MockBinder

	type AliasTortureTest struct {
		S  AString  `json:"s"`
		Sp *AString `json:"sp,omitempty"`
		I  Aint     `json:"i"`
		Ip *Aint    `json:"ip,omitempty"`
		F  Afloat   `json:"f"`
		Fp *Afloat  `json:"fp,omitempty"`
		T  Atime    `json:"t"`
		Tp *Atime   `json:"tp,omitempty"`
		D  Adate    `json:"d"`
		Dp *Adate   `json:"dp,omitempty"`
	}

	now := time.Now().UTC()
	later := now.Add(time.Hour)

	queryParams := url.Values{
		"alias[s]":  {"str"},
		"alias[sp]": {"strp"},
		"alias[i]":  {"1"},
		"alias[ip]": {"2"},
		"alias[f]":  {"3.5"},
		"alias[fp]": {"4.5"},
		"alias[t]":  {now.Format(time.RFC3339Nano)},
		"alias[tp]": {later.Format(time.RFC3339Nano)},
		"alias[d]":  {"2020-11-06"},
		"alias[dp]": {"2020-11-07"},
	}

	dst := new(AliasTortureTest)

	err := BindQueryParameter("deepObject", true, false, "alias", queryParams, &dst)
	require.NoError(t, err)

	var sp AString = "strp"
	var ip Aint = 2
	var fp Afloat = 4.5
	dp := Adate{Time: time.Date(2020, 11, 7, 0, 0, 0, 0, time.UTC)}

	expected := AliasTortureTest{
		S:  "str",
		Sp: &sp,
		I:  1,
		Ip: &ip,
		F:  3.5,
		Fp: &fp,
		T:  now,
		Tp: &later,
		D:  Adate{Time: time.Date(2020, 11, 6, 0, 0, 0, 0, time.UTC)},
		Dp: &dp,
	}

	// Compare field by field, makes errors easier to track.
	assert.EqualValues(t, expected.S, dst.S)
	assert.EqualValues(t, expected.Sp, dst.Sp)
	assert.EqualValues(t, expected.I, dst.I)
	assert.EqualValues(t, expected.Ip, dst.Ip)
	assert.EqualValues(t, expected.F, dst.F)
	assert.EqualValues(t, expected.Fp, dst.Fp)
	assert.EqualValues(t, expected.T, dst.T)
	assert.EqualValues(t, expected.Tp, dst.Tp)
	assert.EqualValues(t, expected.D, dst.D)
	assert.EqualValues(t, expected.Dp, dst.Dp)
}

// bindParamsToExplodedObject has to special case some types. Make sure that
// these non-object types are handled correctly. The other parts of the functionality
// are tested via more generic code above.
func TestBindParamsToExplodedObject(t *testing.T) {
	now := time.Now().UTC()
	values := url.Values{
		"time": {now.Format(time.RFC3339Nano)},
		"date": {"2020-11-06"},
	}

	var dstTime time.Time
	fieldsPresent, err := bindParamsToExplodedObject("time", values, &dstTime)
	assert.NoError(t, err)
	assert.True(t, fieldsPresent)
	assert.EqualValues(t, now, dstTime)

	type AliasedTime time.Time
	var aDstTime AliasedTime
	fieldsPresent, err = bindParamsToExplodedObject("time", values, &aDstTime)
	assert.NoError(t, err)
	assert.True(t, fieldsPresent)
	assert.EqualValues(t, now, aDstTime)

	expectedDate := MockBinder{Time: time.Date(2020, 11, 6, 0, 0, 0, 0, time.UTC)}

	var dstDate MockBinder
	fieldsPresent, err = bindParamsToExplodedObject("date", values, &dstDate)
	assert.NoError(t, err)
	assert.True(t, fieldsPresent)
	assert.EqualValues(t, expectedDate, dstDate)

	var eDstDate EmbeddedMockBinder
	fieldsPresent, err = bindParamsToExplodedObject("date", values, &eDstDate)
	assert.NoError(t, err)
	assert.True(t, fieldsPresent)
	assert.EqualValues(t, expectedDate, dstDate)

	var nTDstDate AnotherMockBinder
	fieldsPresent, err = bindParamsToExplodedObject("date", values, &nTDstDate)
	assert.NoError(t, err)
	assert.True(t, fieldsPresent)
	assert.EqualValues(t, expectedDate, nTDstDate)

	type ObjectWithOptional struct {
		Time *time.Time `json:"time,omitempty"`
	}

	var optDstTime ObjectWithOptional
	fieldsPresent, err = bindParamsToExplodedObject("explodedObject", values, &optDstTime)
	assert.NoError(t, err)
	assert.True(t, fieldsPresent)
	assert.EqualValues(t, &now, optDstTime.Time)
}

// explodedObjectTags binds from a single string even though it is a slice.
type explodedObjectTags []string

func (e *explodedObjectTags) Bind(src string) error {
	*e = strings.Split(src, "|")
	return nil
}

// explodedObjectWords is a slice which parses itself from a single string.
type explodedObjectWords []string

func (e *explodedObjectWords) UnmarshalText(text []byte) error {
	*e = strings.Fields(string(text))
	return nil
}

func TestIsExplodedObjectArrayField(t *testing.T) {
	assert.True(t, isExplodedObjectArrayField(reflect.TypeFor[[]string]()))
	assert.True(t, isExplodedObjectArrayField(reflect.TypeFor[*[]int]()))

	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[string]()))
	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[*int]()))
	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[[]byte]()))
	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[net.IP]()))
	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[explodedObjectTags]()))
	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[*explodedObjectTags]()))
	assert.False(t, isExplodedObjectArrayField(reflect.TypeFor[explodedObjectWords]()))
}

// An array property of an exploded form object repeats its name once per
// element, like a top level exploded array does.
// https://github.com/oapi-codegen/runtime/issues/193
func TestBindExplodedObjectArrayFields(t *testing.T) {
	type QueryFilters struct {
		Limit   *int               `json:"limit,omitempty"`
		OrderBy *[]string          `json:"orderBy,omitempty"`
		IDs     []int              `json:"ids,omitempty"`
		Tags    explodedObjectTags `json:"tags,omitempty"`
	}

	// Generated servers reach the exploded object binder through either of
	// these, so each case runs against both.
	binders := map[string]func(rawQuery string, dest interface{}) error{
		"BindQueryParameter": func(rawQuery string, dest interface{}) error {
			values, err := url.ParseQuery(rawQuery)
			require.NoError(t, err)
			return BindQueryParameter("form", true, false, "queryFilters", values, dest)
		},
		"BindRawQueryParameter": func(rawQuery string, dest interface{}) error {
			return BindRawQueryParameter("form", true, false, "queryFilters", rawQuery, dest)
		},
	}

	limit := 5
	testCases := []struct {
		name     string
		rawQuery string
		expected QueryFilters
	}{
		{
			name:     "multiple values",
			rawQuery: "orderBy=foo&orderBy=bar",
			expected: QueryFilters{OrderBy: &[]string{"foo", "bar"}},
		},
		{
			name:     "single value",
			rawQuery: "orderBy=foo",
			expected: QueryFilters{OrderBy: &[]string{"foo"}},
		},
		{
			name:     "alongside a primitive property",
			rawQuery: "limit=5&orderBy=foo&orderBy=bar",
			expected: QueryFilters{Limit: &limit, OrderBy: &[]string{"foo", "bar"}},
		},
		{
			name:     "commas are not delimiters",
			rawQuery: "orderBy=foo,bar&orderBy=baz",
			expected: QueryFilters{OrderBy: &[]string{"foo,bar", "baz"}},
		},
		{
			name:     "non-pointer slice of integers",
			rawQuery: "ids=3&ids=1&ids=2",
			expected: QueryFilters{IDs: []int{3, 1, 2}},
		},
		{
			name:     "Binder slice binds from one string",
			rawQuery: "tags=a|b",
			expected: QueryFilters{Tags: explodedObjectTags{"a", "b"}},
		},
	}

	for binderName, bind := range binders {
		for _, tc := range testCases {
			t.Run(binderName+"/"+tc.name, func(t *testing.T) {
				var dst *QueryFilters
				require.NoError(t, bind(tc.rawQuery, &dst))
				require.NotNil(t, dst)
				assert.Equal(t, tc.expected, *dst)
			})
		}
	}

	t.Run("element which does not parse", func(t *testing.T) {
		var dst QueryFilters
		_, err := bindParamsToExplodedObject("queryFilters", url.Values{"ids": {"1", "two"}}, &dst)
		require.Error(t, err)
		assert.Nil(t, dst.IDs)
	})

	t.Run("repeated primitive property is still an error", func(t *testing.T) {
		var dst QueryFilters
		_, err := bindParamsToExplodedObject("queryFilters", url.Values{"limit": {"1", "2"}}, &dst)
		assert.EqualError(t, err, "field 'limit' specified multiple times for param 'queryFilters'")
	})

	t.Run("repeated Binder slice is still an error", func(t *testing.T) {
		var dst QueryFilters
		_, err := bindParamsToExplodedObject("queryFilters", url.Values{"tags": {"a", "b"}}, &dst)
		assert.EqualError(t, err, "field 'tags' specified multiple times for param 'queryFilters'")
	})
}

func TestFindRawQueryParam(t *testing.T) {
	tests := []struct {
		name       string
		rawQuery   string
		paramName  string
		wantValues []string
		wantFound  bool
	}{
		{
			name:       "simple value",
			rawQuery:   "color=red",
			paramName:  "color",
			wantValues: []string{"red"},
			wantFound:  true,
		},
		{
			name:       "not found",
			rawQuery:   "color=red",
			paramName:  "size",
			wantValues: nil,
			wantFound:  false,
		},
		{
			name:       "empty query",
			rawQuery:   "",
			paramName:  "color",
			wantValues: nil,
			wantFound:  false,
		},
		{
			name:       "multiple values (exploded)",
			rawQuery:   "color=red&color=blue&color=green",
			paramName:  "color",
			wantValues: []string{"red", "blue", "green"},
			wantFound:  true,
		},
		{
			name:       "comma in value stays encoded",
			rawQuery:   "color=a%2Cb",
			paramName:  "color",
			wantValues: []string{"a%2Cb"},
			wantFound:  true,
		},
		{
			name:       "empty value",
			rawQuery:   "color=",
			paramName:  "color",
			wantValues: []string{""},
			wantFound:  true,
		},
		{
			name:       "no equals sign",
			rawQuery:   "color",
			paramName:  "color",
			wantValues: []string{""},
			wantFound:  true,
		},
		{
			name:       "encoded key",
			rawQuery:   "my%20color=red",
			paramName:  "my color",
			wantValues: []string{"red"},
			wantFound:  true,
		},
		{
			name:       "mixed params",
			rawQuery:   "size=large&color=red&shape=round",
			paramName:  "color",
			wantValues: []string{"red"},
			wantFound:  true,
		},
		{
			name:       "value with special chars",
			rawQuery:   "color=red%26blue%3Dgreen",
			paramName:  "color",
			wantValues: []string{"red%26blue%3Dgreen"},
			wantFound:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			values, found := findRawQueryParam(tt.rawQuery, tt.paramName)
			assert.Equal(t, tt.wantFound, found)
			assert.Equal(t, tt.wantValues, values)
		})
	}
}

func TestBindRawQueryParameter(t *testing.T) {
	type TestObject struct {
		FirstName string `json:"firstName"`
		Role      string `json:"role"`
	}

	t.Run("form/explode=false", func(t *testing.T) {
		t.Run("string slice simple", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", false, true, "color", "color=red,green,blue", &dest)
			require.NoError(t, err)
			assert.Equal(t, []string{"red", "green", "blue"}, dest)
		})

		t.Run("string slice with comma in value", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", false, true, "color", "color=a,b,c%2Cd", &dest)
			require.NoError(t, err)
			assert.Equal(t, []string{"a", "b", "c,d"}, dest)
		})

		t.Run("string slice with multiple special chars", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", false, true, "color", "color=a%2Cb,c%26d,e%3Df", &dest)
			require.NoError(t, err)
			assert.Equal(t, []string{"a,b", "c&d", "e=f"}, dest)
		})

		t.Run("int slice", func(t *testing.T) {
			var dest []int
			err := BindRawQueryParameter("form", false, true, "ids", "ids=1,2,3", &dest)
			require.NoError(t, err)
			assert.Equal(t, []int{1, 2, 3}, dest)
		})

		t.Run("primitive string", func(t *testing.T) {
			var dest string
			err := BindRawQueryParameter("form", false, true, "color", "color=red", &dest)
			require.NoError(t, err)
			assert.Equal(t, "red", dest)
		})

		t.Run("primitive int", func(t *testing.T) {
			var dest int
			err := BindRawQueryParameter("form", false, true, "count", "count=42", &dest)
			require.NoError(t, err)
			assert.Equal(t, 42, dest)
		})

		t.Run("struct (object)", func(t *testing.T) {
			var dest TestObject
			err := BindRawQueryParameter("form", false, true, "id", "id=firstName,Alex,role,admin", &dest)
			require.NoError(t, err)
			assert.Equal(t, TestObject{FirstName: "Alex", Role: "admin"}, dest)
		})

		t.Run("struct with encoded comma in value", func(t *testing.T) {
			var dest TestObject
			err := BindRawQueryParameter("form", false, true, "id", "id=firstName,Alex%2CBob,role,admin", &dest)
			require.NoError(t, err)
			assert.Equal(t, TestObject{FirstName: "Alex,Bob", Role: "admin"}, dest)
		})

		t.Run("required missing", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", false, true, "color", "other=red", &dest)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "required")
		})

		t.Run("optional missing returns nil", func(t *testing.T) {
			var dest *[]string
			err := BindRawQueryParameter("form", false, false, "color", "other=red", &dest)
			require.NoError(t, err)
			assert.Nil(t, dest)
		})

		t.Run("optional present is populated", func(t *testing.T) {
			var dest *string
			err := BindRawQueryParameter("form", false, false, "color", "color=red", &dest)
			require.NoError(t, err)
			require.NotNil(t, dest)
			assert.Equal(t, "red", *dest)
		})

		// Regression test: primitive string with explode=false should not be
		// split on commas. Per the OpenAPI specification, explode has no effect
		// on primitive types.
		t.Run("string with commas required", func(t *testing.T) {
			var dest string
			err := BindRawQueryParameter("form", false, true, "scope", "scope=openid%2Cprofile%2Cemail", &dest)
			require.NoError(t, err)
			assert.Equal(t, "openid,profile,email", dest)
		})

		t.Run("string with commas optional", func(t *testing.T) {
			var dest *string
			err := BindRawQueryParameter("form", false, false, "scope", "scope=openid%2Cprofile%2Cemail", &dest)
			require.NoError(t, err)
			require.NotNil(t, dest)
			assert.Equal(t, "openid,profile,email", *dest)
		})

		t.Run("duplicate param errors", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", false, true, "color", "color=red&color=blue", &dest)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "not exploded")
		})
	})

	t.Run("form/explode=true", func(t *testing.T) {
		t.Run("string slice", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", true, true, "color", "color=red&color=green&color=blue", &dest)
			require.NoError(t, err)
			assert.Equal(t, []string{"red", "green", "blue"}, dest)
		})

		t.Run("int slice", func(t *testing.T) {
			var dest []int
			err := BindRawQueryParameter("form", true, true, "ids", "ids=1&ids=2&ids=3", &dest)
			require.NoError(t, err)
			assert.Equal(t, []int{1, 2, 3}, dest)
		})

		t.Run("primitive", func(t *testing.T) {
			var dest string
			err := BindRawQueryParameter("form", true, true, "color", "color=red", &dest)
			require.NoError(t, err)
			assert.Equal(t, "red", dest)
		})

		t.Run("struct", func(t *testing.T) {
			var dest TestObject
			err := BindRawQueryParameter("form", true, true, "id", "firstName=Alex&role=admin", &dest)
			require.NoError(t, err)
			assert.Equal(t, TestObject{FirstName: "Alex", Role: "admin"}, dest)
		})

		t.Run("required missing", func(t *testing.T) {
			var dest []string
			err := BindRawQueryParameter("form", true, true, "color", "other=red", &dest)
			assert.Error(t, err)
		})

		t.Run("optional missing", func(t *testing.T) {
			var dest *string
			err := BindRawQueryParameter("form", true, false, "color", "other=red", &dest)
			require.NoError(t, err)
			assert.Nil(t, dest)
		})
	})

	t.Run("deepObject/explode=true", func(t *testing.T) {
		type ID struct {
			FirstName *string `json:"firstName"`
			Role      string  `json:"role"`
		}
		var dest ID
		err := BindRawQueryParameter("deepObject", true, false, "id", "id%5BfirstName%5D=Alex&id%5Brole%5D=admin", &dest)
		require.NoError(t, err)
		expectedName := "Alex"
		assert.Equal(t, ID{FirstName: &expectedName, Role: "admin"}, dest)
	})

	t.Run("error cases", func(t *testing.T) {
		t.Run("deepObject explode=false", func(t *testing.T) {
			var dest TestObject
			err := BindRawQueryParameter("deepObject", false, true, "id", "id=foo", &dest)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "exploded")
		})

		// Note: spaceDelimited and pipeDelimited are now supported
		// and have their own test functions below.

		t.Run("unknown style", func(t *testing.T) {
			var dest string
			err := BindRawQueryParameter("unknown", false, true, "color", "color=red", &dest)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "invalid")
		})
	})
}

func TestRoundTripQueryParameter(t *testing.T) {
	type TestObject struct {
		FirstName string `json:"firstName"`
		Role      string `json:"role"`
	}

	tests := []struct {
		name      string
		style     string
		explode   bool
		paramName string
		value     interface{}
		dest      interface{} // pointer to zero value of dest type
		expected  interface{} // expected value after round-trip
	}{
		{
			name:      "form/false string slice",
			style:     "form",
			explode:   false,
			paramName: "color",
			value:     []string{"red", "green", "blue"},
			dest:      &[]string{},
			expected:  []string{"red", "green", "blue"},
		},
		{
			name:      "form/false string slice with commas",
			style:     "form",
			explode:   false,
			paramName: "color",
			value:     []string{"a,b", "c", "d,e,f"},
			dest:      &[]string{},
			expected:  []string{"a,b", "c", "d,e,f"},
		},
		{
			name:      "form/false int slice",
			style:     "form",
			explode:   false,
			paramName: "ids",
			value:     []int{1, 2, 3},
			dest:      &[]int{},
			expected:  []int{1, 2, 3},
		},
		{
			name:      "form/false primitive string",
			style:     "form",
			explode:   false,
			paramName: "color",
			value:     "red",
			dest:      new(string),
			expected:  "red",
		},
		{
			name:      "form/false struct",
			style:     "form",
			explode:   false,
			paramName: "id",
			value:     TestObject{FirstName: "Alex", Role: "admin"},
			dest:      &TestObject{},
			expected:  TestObject{FirstName: "Alex", Role: "admin"},
		},
		{
			name:      "form/true string slice",
			style:     "form",
			explode:   true,
			paramName: "color",
			value:     []string{"red", "green", "blue"},
			dest:      &[]string{},
			expected:  []string{"red", "green", "blue"},
		},
		{
			name:      "form/true int slice",
			style:     "form",
			explode:   true,
			paramName: "ids",
			value:     []int{1, 2, 3},
			dest:      &[]int{},
			expected:  []int{1, 2, 3},
		},
		{
			name:      "form/true struct",
			style:     "form",
			explode:   true,
			paramName: "id",
			value:     TestObject{FirstName: "Alex", Role: "admin"},
			dest:      &TestObject{},
			expected:  TestObject{FirstName: "Alex", Role: "admin"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Serialize
			raw, err := StyleParamWithLocation(tt.style, tt.explode, tt.paramName, ParamLocationQuery, tt.value)
			require.NoError(t, err, "StyleParamWithLocation failed")

			// Deserialize
			err = BindRawQueryParameter(tt.style, tt.explode, true, tt.paramName, raw, tt.dest)
			require.NoError(t, err, "BindRawQueryParameter failed for raw=%q", raw)

			// Compare
			actual := reflect.ValueOf(tt.dest).Elem().Interface()
			assert.Equal(t, tt.expected, actual)
		})
	}

	t.Run("deepObject/true struct", func(t *testing.T) {
		original := TestObject{FirstName: "Alex", Role: "admin"}

		raw, err := StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, original)
		require.NoError(t, err)

		var dest TestObject
		err = BindRawQueryParameter("deepObject", true, true, "id", raw, &dest)
		require.NoError(t, err)
		assert.Equal(t, original, dest)
	})
}

func TestBindStyledParameterWithOptions_LabelPrimitive(t *testing.T) {
	tests := []struct {
		name    string
		explode bool
		value   string
		want    int32
	}{
		{"non-exploded", false, ".5", 5},
		{"exploded", true, ".5", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dest int32
			err := BindStyledParameterWithOptions("label", "param", tt.value, &dest, BindStyledParameterOptions{
				ParamLocation: ParamLocationPath,
				Explode:       tt.explode,
				Required:      true,
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, dest)
		})
	}
}

func TestBindStyledParameterWithOptions_MatrixPrimitive(t *testing.T) {
	tests := []struct {
		name    string
		explode bool
		value   string
		want    int32
	}{
		{"non-exploded", false, ";param=5", 5},
		{"exploded", true, ";param=5", 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var dest int32
			err := BindStyledParameterWithOptions("matrix", "param", tt.value, &dest, BindStyledParameterOptions{
				ParamLocation: ParamLocationPath,
				Explode:       tt.explode,
				Required:      true,
			})
			require.NoError(t, err)
			assert.Equal(t, tt.want, dest)
		})
	}
}

func TestBindStyledParameterWithLocation(t *testing.T) {
	t.Run("bigNumber", func(t *testing.T) {
		expectedBig := big.NewInt(12345678910)
		var dstBigNumber big.Int

		err := BindStyledParameterWithOptions("simple", "id", "12345678910", &dstBigNumber, BindStyledParameterOptions{
			ParamLocation: ParamLocationUndefined,
			Explode:       false,
			Required:      false,
		})
		assert.NoError(t, err)
		assert.Equal(t, *expectedBig, dstBigNumber)
	})

	t.Run("object", func(t *testing.T) {
		type Object struct {
			Key1 string `json:"key1"`
			Key2 string `json:"key2"`
		}
		expectedObject := Object{
			Key1: "value1",
			Key2: "42",
		}
		var dstObject Object

		err := BindStyledParameterWithOptions("simple", "map", "key1,value1,key2,42", &dstObject, BindStyledParameterOptions{
			ParamLocation: ParamLocationUndefined,
			Explode:       false,
			Required:      false,
		})
		assert.NoError(t, err)
		assert.EqualValues(t, expectedObject, dstObject)
	})

	t.Run("map", func(t *testing.T) {
		expectedMap := map[string]any{
			"key1": "value1",
			"key2": "42",
		}
		var dstMap map[string]any

		err := BindStyledParameterWithOptions("simple", "map", "key1,value1,key2,42", &dstMap, BindStyledParameterOptions{
			ParamLocation: ParamLocationUndefined,
			Explode:       false,
			Required:      false,
		})
		assert.NoError(t, err)
		assert.EqualValues(t, expectedMap, dstMap)
	})
}

// TestBindStyledParameter_HeaderWithCommas reproduces
// https://github.com/oapi-codegen/runtime/issues/114
// Header parameters using simple style should accept string values containing
// commas without treating them as array delimiters.
func TestBindStyledParameter_HeaderWithCommas(t *testing.T) {
	t.Run("primitive string with commas", func(t *testing.T) {
		var dest string
		// A JSON string header value that happens to contain commas.
		err := BindStyledParameterWithOptions("simple", "X-My-Header", `{"key":"value","other":"data"}`, &dest, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Explode:       false,
			Required:      true,
		})
		assert.NoError(t, err)
		assert.Equal(t, `{"key":"value","other":"data"}`, dest)
	})

	t.Run("primitive string with many commas", func(t *testing.T) {
		var dest string
		err := BindStyledParameterWithOptions("simple", "X-My-Header", "a,b,c,d,e", &dest, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Explode:       false,
			Required:      true,
		})
		assert.NoError(t, err)
		assert.Equal(t, "a,b,c,d,e", dest)
	})

	t.Run("primitive string without commas still works", func(t *testing.T) {
		var dest string
		err := BindStyledParameterWithOptions("simple", "X-My-Header", "simple-value", &dest, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Explode:       false,
			Required:      true,
		})
		assert.NoError(t, err)
		assert.Equal(t, "simple-value", dest)
	})

	t.Run("array of strings still splits on commas", func(t *testing.T) {
		var dest []string
		err := BindStyledParameterWithOptions("simple", "X-My-Header", "a,b,c", &dest, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Explode:       false,
			Required:      true,
		})
		assert.NoError(t, err)
		assert.Equal(t, []string{"a", "b", "c"}, dest)
	})
}

func TestBindQueryParameter_SpaceDelimited(t *testing.T) {
	t.Run("unexploded int array", func(t *testing.T) {
		var dest []int
		q := make(url.Values)
		q.Set("ids", "3 4 5")
		err := BindQueryParameterWithOptions("spaceDelimited", false, true, "ids", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("unexploded string array", func(t *testing.T) {
		var dest []string
		q := make(url.Values)
		q.Set("color", "red green blue")
		err := BindQueryParameterWithOptions("spaceDelimited", false, true, "color", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{"red", "green", "blue"}, dest)
	})

	t.Run("exploded int array", func(t *testing.T) {
		var dest []int
		q := make(url.Values)
		q["ids"] = []string{"3", "4", "5"}
		err := BindQueryParameterWithOptions("spaceDelimited", true, true, "ids", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("optional missing", func(t *testing.T) {
		var dest *[]int
		q := make(url.Values)
		err := BindQueryParameterWithOptions("spaceDelimited", false, false, "ids", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Nil(t, dest)
	})

	t.Run("required missing", func(t *testing.T) {
		var dest []int
		q := make(url.Values)
		err := BindQueryParameterWithOptions("spaceDelimited", false, true, "ids", q, &dest, BindQueryParameterOptions{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "required")
	})
}

func TestBindQueryParameter_PipeDelimited(t *testing.T) {
	t.Run("unexploded int array", func(t *testing.T) {
		var dest []int
		q := make(url.Values)
		q.Set("ids", "3|4|5")
		err := BindQueryParameterWithOptions("pipeDelimited", false, true, "ids", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("unexploded string array", func(t *testing.T) {
		var dest []string
		q := make(url.Values)
		q.Set("color", "red|green|blue")
		err := BindQueryParameterWithOptions("pipeDelimited", false, true, "color", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Equal(t, []string{"red", "green", "blue"}, dest)
	})

	t.Run("exploded int array", func(t *testing.T) {
		var dest []int
		q := make(url.Values)
		q["ids"] = []string{"3", "4", "5"}
		err := BindQueryParameterWithOptions("pipeDelimited", true, true, "ids", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("optional missing", func(t *testing.T) {
		var dest *[]int
		q := make(url.Values)
		err := BindQueryParameterWithOptions("pipeDelimited", false, false, "ids", q, &dest, BindQueryParameterOptions{})
		require.NoError(t, err)
		assert.Nil(t, dest)
	})

	t.Run("required missing", func(t *testing.T) {
		var dest []int
		q := make(url.Values)
		err := BindQueryParameterWithOptions("pipeDelimited", false, true, "ids", q, &dest, BindQueryParameterOptions{})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "required")
	})
}

func TestBindRawQueryParameter_SpaceDelimited(t *testing.T) {
	t.Run("unexploded with %20", func(t *testing.T) {
		var dest []int
		err := BindRawQueryParameter("spaceDelimited", false, true, "ids", "ids=3%204%205", &dest)
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("unexploded with +", func(t *testing.T) {
		var dest []int
		err := BindRawQueryParameter("spaceDelimited", false, true, "ids", "ids=3+4+5", &dest)
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("unexploded strings", func(t *testing.T) {
		var dest []string
		err := BindRawQueryParameter("spaceDelimited", false, true, "color", "color=red%20green%20blue", &dest)
		require.NoError(t, err)
		assert.Equal(t, []string{"red", "green", "blue"}, dest)
	})

	t.Run("exploded", func(t *testing.T) {
		var dest []int
		err := BindRawQueryParameter("spaceDelimited", true, true, "ids", "ids=3&ids=4&ids=5", &dest)
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("optional missing", func(t *testing.T) {
		var dest *[]int
		err := BindRawQueryParameter("spaceDelimited", false, false, "ids", "other=val", &dest)
		require.NoError(t, err)
		assert.Nil(t, dest)
	})
}

func TestBindRawQueryParameter_PipeDelimited(t *testing.T) {
	t.Run("unexploded", func(t *testing.T) {
		var dest []int
		err := BindRawQueryParameter("pipeDelimited", false, true, "ids", "ids=3|4|5", &dest)
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("unexploded strings", func(t *testing.T) {
		var dest []string
		err := BindRawQueryParameter("pipeDelimited", false, true, "color", "color=red|green|blue", &dest)
		require.NoError(t, err)
		assert.Equal(t, []string{"red", "green", "blue"}, dest)
	})

	t.Run("exploded", func(t *testing.T) {
		var dest []int
		err := BindRawQueryParameter("pipeDelimited", true, true, "ids", "ids=3&ids=4&ids=5", &dest)
		require.NoError(t, err)
		assert.Equal(t, []int{3, 4, 5}, dest)
	})

	t.Run("optional missing", func(t *testing.T) {
		var dest *[]int
		err := BindRawQueryParameter("pipeDelimited", false, false, "ids", "other=val", &dest)
		require.NoError(t, err)
		assert.Nil(t, dest)
	})
}

func TestRoundTripQueryParameter_Delimited(t *testing.T) {
	tests := []struct {
		name      string
		style     string
		explode   bool
		paramName string
		value     interface{}
		dest      interface{}
		expected  interface{}
	}{
		{
			name:      "spaceDelimited/false int slice",
			style:     "spaceDelimited",
			explode:   false,
			paramName: "ids",
			value:     []int{1, 2, 3},
			dest:      &[]int{},
			expected:  []int{1, 2, 3},
		},
		{
			name:      "spaceDelimited/false string slice",
			style:     "spaceDelimited",
			explode:   false,
			paramName: "color",
			value:     []string{"red", "green", "blue"},
			dest:      &[]string{},
			expected:  []string{"red", "green", "blue"},
		},
		{
			name:      "spaceDelimited/true int slice",
			style:     "spaceDelimited",
			explode:   true,
			paramName: "ids",
			value:     []int{1, 2, 3},
			dest:      &[]int{},
			expected:  []int{1, 2, 3},
		},
		{
			name:      "pipeDelimited/false int slice",
			style:     "pipeDelimited",
			explode:   false,
			paramName: "ids",
			value:     []int{1, 2, 3},
			dest:      &[]int{},
			expected:  []int{1, 2, 3},
		},
		{
			name:      "pipeDelimited/false string slice",
			style:     "pipeDelimited",
			explode:   false,
			paramName: "color",
			value:     []string{"red", "green", "blue"},
			dest:      &[]string{},
			expected:  []string{"red", "green", "blue"},
		},
		{
			name:      "pipeDelimited/true int slice",
			style:     "pipeDelimited",
			explode:   true,
			paramName: "ids",
			value:     []int{1, 2, 3},
			dest:      &[]int{},
			expected:  []int{1, 2, 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := StyleParamWithLocation(tt.style, tt.explode, tt.paramName, ParamLocationQuery, tt.value)
			require.NoError(t, err, "StyleParamWithLocation failed")

			err = BindRawQueryParameter(tt.style, tt.explode, true, tt.paramName, raw, tt.dest)
			require.NoError(t, err, "BindRawQueryParameter failed for raw=%q", raw)

			actual := reflect.ValueOf(tt.dest).Elem().Interface()
			assert.Equal(t, tt.expected, actual)
		})
	}
}

// TestBindStyledParameterValueIsUnescaped covers issue #35: routers differ
// in whether they deliver path parameters raw or already decoded, so the
// generated wrapper declares it via ValueIsUnescaped rather than the binder
// unconditionally unescaping (which double-decoded values containing
// literal percent signs). The zero value preserves the historical
// unescaping for existing callers.
func TestBindStyledParameterValueIsUnescaped(t *testing.T) {
	var dst string

	// By default, values are treated as escaped and unescaped by location —
	// the historical behavior of existing generated code.
	err := BindStyledParameterWithOptions("simple", "param1", "discount%2520", &dst, BindStyledParameterOptions{
		ParamLocation: ParamLocationPath,
		Required:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, "discount%20", dst)

	err = BindStyledParameterWithOptions("form", "param1", "a+b%2Fc", &dst, BindStyledParameterOptions{
		ParamLocation: ParamLocationQuery,
		Required:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, "a b/c", dst)

	// A router-decoded value binds verbatim when the wrapper says so: a
	// value that legitimately contains a percent sequence is not decoded
	// again...
	err = BindStyledParameterWithOptions("simple", "param1", "discount%20", &dst, BindStyledParameterOptions{
		ParamLocation:    ParamLocationPath,
		Required:         true,
		ValueIsUnescaped: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "discount%20", dst)

	// ...and a bare percent doesn't fail as an invalid escape.
	err = BindStyledParameterWithOptions("simple", "param1", "15%off", &dst, BindStyledParameterOptions{
		ParamLocation:    ParamLocationPath,
		Required:         true,
		ValueIsUnescaped: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "15%off", dst)

	// The deprecated entry points always unescaped; the zero value keeps
	// that behavior for the old generated code that calls them.
	err = BindStyledParameterWithLocation("simple", false, "param1", ParamLocationPath, "discount%2520", &dst)
	require.NoError(t, err)
	assert.Equal(t, "discount%20", dst)

	err = BindStyledParameter("simple", false, "param1", "a+b", &dst)
	require.NoError(t, err)
	assert.Equal(t, "a b", dst)
}

// TestBindStyledParameterWithOptions_PathStyles pins the behavior of the
// label and matrix styles through the public entry point for every kind of
// destination the binder dispatches on (primitive, slice, struct, map), in
// both exploded and non-exploded form, plus the malformed inputs each style
// rejects. It exists so that a change to the primitive branch of
// BindStyledParameterWithOptions cannot silently alter any of the others.
func TestBindStyledParameterWithOptions_PathStyles(t *testing.T) {
	type Object struct {
		Role      string `json:"role"`
		FirstName string `json:"firstName"`
	}

	tests := []struct {
		name    string
		style   string
		explode bool
		value   string
		dest    interface{} // pointer to zero value of the destination type
		want    interface{} // expected value after binding; ignored if wantErr
		wantErr string      // substring of the expected error, empty for success
	}{
		// label, non-exploded
		{"label/int", "label", false, ".5", new(int32), int32(5), ""},
		{"label/string", "label", false, ".blue", new(string), "blue", ""},
		{"label/string slice", "label", false, ".blue,black,brown", new([]string), []string{"blue", "black", "brown"}, ""},
		{"label/int slice", "label", false, ".3,4,5", new([]int), []int{3, 4, 5}, ""},
		{"label/single element slice", "label", false, ".blue", new([]string), []string{"blue"}, ""},
		{"label/struct", "label", false, ".role,admin,firstName,Alex", new(Object), Object{Role: "admin", FirstName: "Alex"}, ""},
		{"label/map", "label", false, ".role,admin,firstName,Alex", new(map[string]string), map[string]string{"role": "admin", "firstName": "Alex"}, ""},
		{"label/missing prefix int", "label", false, "5", new(int32), nil, "should start with '.'"},
		{"label/missing prefix slice", "label", false, "3,4,5", new([]int), nil, "should start with '.'"},
		{"label/missing prefix struct", "label", false, "role,admin", new(Object), nil, "should start with '.'"},
		{"label/not a number", "label", false, ".abc", new(int32), nil, "error binding"},

		// label, exploded
		{"label/explode/int", "label", true, ".5", new(int32), int32(5), ""},
		{"label/explode/string", "label", true, ".blue", new(string), "blue", ""},
		{"label/explode/string slice", "label", true, ".blue.black.brown", new([]string), []string{"blue", "black", "brown"}, ""},
		{"label/explode/int slice", "label", true, ".3.4.5", new([]int), []int{3, 4, 5}, ""},
		{"label/explode/single element slice", "label", true, ".blue", new([]string), []string{"blue"}, ""},
		{"label/explode/struct", "label", true, ".role=admin.firstName=Alex", new(Object), Object{Role: "admin", FirstName: "Alex"}, ""},
		{"label/explode/map", "label", true, ".role=admin.firstName=Alex", new(map[string]string), map[string]string{"role": "admin", "firstName": "Alex"}, ""},
		{"label/explode/missing prefix int", "label", true, "5", new(int32), nil, "should start with '.'"},
		{"label/explode/missing prefix slice", "label", true, "3.4.5", new([]int), nil, "should start with '.'"},
		{"label/explode/missing prefix struct", "label", true, "role=admin", new(Object), nil, "should start with '.'"},

		// matrix, non-exploded
		{"matrix/int", "matrix", false, ";param=5", new(int32), int32(5), ""},
		{"matrix/string", "matrix", false, ";param=blue", new(string), "blue", ""},
		{"matrix/string slice", "matrix", false, ";param=blue,black,brown", new([]string), []string{"blue", "black", "brown"}, ""},
		{"matrix/int slice", "matrix", false, ";param=3,4,5", new([]int), []int{3, 4, 5}, ""},
		{"matrix/single element slice", "matrix", false, ";param=blue", new([]string), []string{"blue"}, ""},
		{"matrix/struct", "matrix", false, ";param=role,admin,firstName,Alex", new(Object), Object{Role: "admin", FirstName: "Alex"}, ""},
		{"matrix/map", "matrix", false, ";param=role,admin,firstName,Alex", new(map[string]string), map[string]string{"role": "admin", "firstName": "Alex"}, ""},
		{"matrix/missing prefix int", "matrix", false, "5", new(int32), nil, "to start with ;param="},
		{"matrix/missing name int", "matrix", false, ";5", new(int32), nil, "to start with ;param="},
		{"matrix/wrong name int", "matrix", false, ";other=5", new(int32), nil, "to start with ;param="},
		{"matrix/missing prefix slice", "matrix", false, "3,4,5", new([]int), nil, "to start with ;param="},
		{"matrix/missing prefix struct", "matrix", false, "role,admin", new(Object), nil, "to start with ;param="},

		// matrix, exploded
		{"matrix/explode/int", "matrix", true, ";param=5", new(int32), int32(5), ""},
		{"matrix/explode/string", "matrix", true, ";param=blue", new(string), "blue", ""},
		{"matrix/explode/string slice", "matrix", true, ";param=blue;param=black;param=brown", new([]string), []string{"blue", "black", "brown"}, ""},
		{"matrix/explode/int slice", "matrix", true, ";param=3;param=4;param=5", new([]int), []int{3, 4, 5}, ""},
		{"matrix/explode/single element slice", "matrix", true, ";param=blue", new([]string), []string{"blue"}, ""},
		{"matrix/explode/struct", "matrix", true, ";role=admin;firstName=Alex", new(Object), Object{Role: "admin", FirstName: "Alex"}, ""},
		{"matrix/explode/map", "matrix", true, ";role=admin;firstName=Alex", new(map[string]string), map[string]string{"role": "admin", "firstName": "Alex"}, ""},
		{"matrix/explode/missing prefix int", "matrix", true, "param=5", new(int32), nil, "should start with ';'"},
		{"matrix/explode/missing prefix slice", "matrix", true, "param=3;param=4", new([]int), nil, "should start with ';'"},
		{"matrix/explode/missing prefix struct", "matrix", true, "role=admin", new(Object), nil, "should start with ';'"},
		// The exploded matrix splitter has always tolerated a missing
		// "name=" on individual values. Pinned so the fix does not tighten it.
		{"matrix/explode/missing name int (lenient)", "matrix", true, ";5", new(int32), int32(5), ""},
		{"matrix/explode/missing name slice (lenient)", "matrix", true, ";3;param=4;5", new([]int), []int{3, 4, 5}, ""},

		// Required parameters reject an empty value before any style handling.
		{"label/required empty", "label", false, "", new(string), nil, "is empty"},
		{"matrix/required empty", "matrix", false, "", new(string), nil, "is empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := BindStyledParameterWithOptions(tt.style, "param", tt.value, tt.dest, BindStyledParameterOptions{
				ParamLocation: ParamLocationPath,
				Explode:       tt.explode,
				Required:      true,
			})
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			actual := reflect.ValueOf(tt.dest).Elem().Interface()
			assert.Equal(t, tt.want, actual)
		})
	}
}

// TestRoundTripPathParameter serializes a value as a path parameter with
// StyleParamWithOptions, decodes the segment the way a router does before
// handing it to generated code, and binds it back with ValueIsUnescaped set.
// Every value the client can emit must bind back to itself.
//
// The delimiter-bearing scalar cases reproduce
// https://github.com/oapi-codegen/runtime/issues/175: a scalar's value is
// data, so a comma, period or semicolon inside it must survive the trip.
func TestRoundTripPathParameter(t *testing.T) {
	type Object struct {
		FirstName string `json:"firstName"`
		Role      string `json:"role"`
	}

	tests := []struct {
		name    string
		style   string
		explode bool
		value   interface{}
		dest    interface{} // pointer to zero value of the destination type
	}{
		// simple
		{"simple/false string", "simple", false, "blue", new(string)},
		{"simple/true string", "simple", true, "blue", new(string)},
		{"simple/false int", "simple", false, 42, new(int)},
		{"simple/false string slice", "simple", false, []string{"blue", "black", "brown"}, new([]string)},
		{"simple/true string slice", "simple", true, []string{"blue", "black", "brown"}, new([]string)},
		{"simple/false int slice", "simple", false, []int{3, 4, 5}, new([]int)},
		{"simple/false struct", "simple", false, Object{FirstName: "Alex", Role: "admin"}, new(Object)},
		{"simple/true struct", "simple", true, Object{FirstName: "Alex", Role: "admin"}, new(Object)},
		{"simple/false string with comma", "simple", false, "big,red", new(string)},
		{"simple/false string with slash", "simple", false, "a/b", new(string)},
		{"simple/false string with space", "simple", false, "big red", new(string)},

		// label
		{"label/false string", "label", false, "blue", new(string)},
		{"label/true string", "label", true, "blue", new(string)},
		{"label/false int", "label", false, 42, new(int)},
		{"label/true int", "label", true, 42, new(int)},
		{"label/false string slice", "label", false, []string{"blue", "black", "brown"}, new([]string)},
		{"label/true string slice", "label", true, []string{"blue", "black", "brown"}, new([]string)},
		{"label/false int slice", "label", false, []int{3, 4, 5}, new([]int)},
		{"label/true int slice", "label", true, []int{3, 4, 5}, new([]int)},
		{"label/false struct", "label", false, Object{FirstName: "Alex", Role: "admin"}, new(Object)},
		{"label/true struct", "label", true, Object{FirstName: "Alex", Role: "admin"}, new(Object)},
		{"label/false string with slash", "label", false, "a/b", new(string)},
		{"label/false string with space", "label", false, "big red", new(string)},
		// issue #175
		{"label/false string with comma", "label", false, "big,red", new(string)},
		{"label/true string with period", "label", true, "big.red", new(string)},
		{"label/false string with period", "label", false, "big.red", new(string)},
		{"label/true string with comma", "label", true, "big,red", new(string)},
		{"label/true string with semicolon", "label", true, "big;red", new(string)},

		// matrix
		{"matrix/false string", "matrix", false, "blue", new(string)},
		{"matrix/true string", "matrix", true, "blue", new(string)},
		{"matrix/false int", "matrix", false, 42, new(int)},
		{"matrix/true int", "matrix", true, 42, new(int)},
		{"matrix/false string slice", "matrix", false, []string{"blue", "black", "brown"}, new([]string)},
		{"matrix/true string slice", "matrix", true, []string{"blue", "black", "brown"}, new([]string)},
		{"matrix/false int slice", "matrix", false, []int{3, 4, 5}, new([]int)},
		{"matrix/true int slice", "matrix", true, []int{3, 4, 5}, new([]int)},
		{"matrix/false struct", "matrix", false, Object{FirstName: "Alex", Role: "admin"}, new(Object)},
		{"matrix/true struct", "matrix", true, Object{FirstName: "Alex", Role: "admin"}, new(Object)},
		{"matrix/false string with slash", "matrix", false, "a/b", new(string)},
		{"matrix/false string with space", "matrix", false, "big red", new(string)},
		// issue #175
		{"matrix/false string with comma", "matrix", false, "big,red", new(string)},
		{"matrix/true string with semicolon", "matrix", true, "big;red", new(string)},
		{"matrix/false string with semicolon", "matrix", false, "big;red", new(string)},
		{"matrix/true string with comma", "matrix", true, "big,red", new(string)},
		{"matrix/true string with equals", "matrix", true, "a=b", new(string)},
		{"matrix/true string with own prefix", "matrix", true, "color=red", new(string)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoded, err := StyleParamWithOptions(tt.style, tt.explode, "color", tt.value, StyleParamOptions{
				ParamLocation: ParamLocationPath,
			})
			require.NoError(t, err, "StyleParamWithOptions failed")

			// A router such as net/http.ServeMux decodes the path segment
			// before generated code sees it.
			decoded, err := url.PathUnescape(encoded)
			require.NoError(t, err, "PathUnescape failed for %q", encoded)

			err = BindStyledParameterWithOptions(tt.style, "color", decoded, tt.dest, BindStyledParameterOptions{
				ParamLocation:    ParamLocationPath,
				Explode:          tt.explode,
				Required:         true,
				ValueIsUnescaped: true,
			})
			require.NoError(t, err, "BindStyledParameterWithOptions failed for encoded=%q decoded=%q", encoded, decoded)

			actual := reflect.ValueOf(tt.dest).Elem().Interface()
			assert.Equal(t, tt.value, actual, "round trip changed the value (encoded=%q decoded=%q)", encoded, decoded)
		})
	}
}

// A property of an exploded form object which is present in the query string,
// but can't be bound, is an error. It used to be reported as though the whole
// parameter were absent: silently for an optional parameter, and as a
// RequiredParameterError for a required one.
// https://github.com/oapi-codegen/runtime/issues/193
func TestBindExplodedObjectFieldErrors(t *testing.T) {
	type QueryFilters struct {
		Limit  *int    `json:"limit,omitempty"`
		Cursor *string `json:"cursor,omitempty"`
	}

	// Generated servers reach the exploded object binder through either of
	// these, so each case runs against both.
	binders := map[string]func(required bool, rawQuery string, dest interface{}) error{
		"BindQueryParameter": func(required bool, rawQuery string, dest interface{}) error {
			values, err := url.ParseQuery(rawQuery)
			require.NoError(t, err)
			return BindQueryParameter("form", true, required, "queryFilters", values, dest)
		},
		"BindRawQueryParameter": func(required bool, rawQuery string, dest interface{}) error {
			return BindRawQueryParameter("form", true, required, "queryFilters", rawQuery, dest)
		},
	}

	badQueries := map[string]string{
		"value which does not parse":      "limit=abc",
		"primitive specified twice":       "limit=1&limit=2",
		"bad value beside a good one":     "cursor=xyz&limit=abc",
		"good value before a bad one":     "limit=1&cursor=a&cursor=b",
		"unrelated arguments are ignored": "other=1&limit=abc",
	}

	for binderName, bind := range binders {
		for name, rawQuery := range badQueries {
			t.Run(binderName+"/optional/"+name, func(t *testing.T) {
				var dst *QueryFilters
				err := bind(false, rawQuery, &dst)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "queryFilters")
				assert.Nil(t, dst)
			})

			t.Run(binderName+"/required/"+name, func(t *testing.T) {
				var dst QueryFilters
				err := bind(true, rawQuery, &dst)
				require.Error(t, err)
				assert.Contains(t, err.Error(), "queryFilters")
				var requiredErr *RequiredParameterError
				assert.NotErrorAs(t, err, &requiredErr)
			})
		}

		t.Run(binderName+"/optional/absent is not an error", func(t *testing.T) {
			var dst *QueryFilters
			require.NoError(t, bind(false, "other=1", &dst))
			assert.Nil(t, dst)
		})

		t.Run(binderName+"/required/absent is a RequiredParameterError", func(t *testing.T) {
			var dst QueryFilters
			err := bind(true, "other=1", &dst)
			var requiredErr *RequiredParameterError
			require.ErrorAs(t, err, &requiredErr)
			assert.Equal(t, "queryFilters", requiredErr.ParamName)
		})

		t.Run(binderName+"/valid fields still bind", func(t *testing.T) {
			var dst *QueryFilters
			require.NoError(t, bind(false, "limit=5&cursor=xyz", &dst))
			require.NotNil(t, dst)
			assert.Equal(t, 5, *dst.Limit)
			assert.Equal(t, "xyz", *dst.Cursor)
		})
	}
}

// Properties of an exploded form object bind one at a time through
// BindStringToObject, with a **T destination for an optional property, so
// they depend on it finding the parsing logic of the type behind the pointer.
// https://github.com/oapi-codegen/runtime/issues/196
func TestBindExplodedObjectSelfParsingFields(t *testing.T) {
	type Filters struct {
		Tags     explodedObjectTags   `json:"tags,omitempty"`
		OptTags  *explodedObjectTags  `json:"optTags,omitempty"`
		Words    explodedObjectWords  `json:"words,omitempty"`
		OptWords *explodedObjectWords `json:"optWords,omitempty"`
		IP       net.IP               `json:"ip,omitempty"`
		OptIP    *net.IP              `json:"optIp,omitempty"`
	}

	rawQuery := "tags=a|b&optTags=c|d&words=e+f&optWords=g+h&ip=192.0.2.1&optIp=192.0.2.2"

	check := func(t *testing.T, dst *Filters) {
		require.NotNil(t, dst)
		assert.Equal(t, explodedObjectTags{"a", "b"}, dst.Tags)
		require.NotNil(t, dst.OptTags)
		assert.Equal(t, explodedObjectTags{"c", "d"}, *dst.OptTags)
		assert.Equal(t, explodedObjectWords{"e", "f"}, dst.Words)
		require.NotNil(t, dst.OptWords)
		assert.Equal(t, explodedObjectWords{"g", "h"}, *dst.OptWords)
		assert.True(t, net.IPv4(192, 0, 2, 1).Equal(dst.IP))
		require.NotNil(t, dst.OptIP)
		assert.True(t, net.IPv4(192, 0, 2, 2).Equal(*dst.OptIP))
	}

	t.Run("BindQueryParameter", func(t *testing.T) {
		values, err := url.ParseQuery(rawQuery)
		require.NoError(t, err)
		var dst *Filters
		require.NoError(t, BindQueryParameter("form", true, false, "filters", values, &dst))
		check(t, dst)
	})

	t.Run("BindRawQueryParameter", func(t *testing.T) {
		var dst *Filters
		require.NoError(t, BindRawQueryParameter("form", true, false, "filters", rawQuery, &dst))
		check(t, dst)
	})
}

// The properties of a styled object arrive as text, but they bind into the
// types the schema gives them. The values below are the OpenAPI
// specification's own style examples for the object {"R": 100, "G": 200,
// "B": 150}: https://spec.openapis.org/oas/v3.1.1.html#style-examples
func TestBindStyledObjectPropertyTypes(t *testing.T) {
	type Color struct {
		R int `json:"R"`
		G int `json:"G"`
		B int `json:"B"`
	}
	want := Color{R: 100, G: 200, B: 150}

	pathTests := []struct {
		style   string
		explode bool
		value   string
	}{
		{"simple", false, "R,100,G,200,B,150"},
		{"simple", true, "R=100,G=200,B=150"},
		{"label", false, ".R,100,G,200,B,150"},
		{"label", true, ".R=100.G=200.B=150"},
		{"matrix", false, ";color=R,100,G,200,B,150"},
		{"matrix", true, ";R=100;G=200;B=150"},
	}
	for _, tt := range pathTests {
		t.Run(fmt.Sprintf("%s/explode=%v", tt.style, tt.explode), func(t *testing.T) {
			var dst Color
			err := BindStyledParameterWithOptions(tt.style, "color", tt.value, &dst, BindStyledParameterOptions{
				ParamLocation: ParamLocationPath,
				Explode:       tt.explode,
				Required:      true,
			})
			require.NoError(t, err)
			assert.Equal(t, want, dst)
		})
	}

	t.Run("form/explode=false", func(t *testing.T) {
		var dst Color
		require.NoError(t, BindRawQueryParameter("form", false, true, "color", "color=R,100,G,200,B,150", &dst))
		assert.Equal(t, want, dst)

		var optional *Color
		values := url.Values{"color": {"R,100,G,200,B,150"}}
		require.NoError(t, BindQueryParameter("form", false, false, "color", values, &optional))
		require.NotNil(t, optional)
		assert.Equal(t, want, *optional)
	})

	t.Run("map", func(t *testing.T) {
		var dst map[string]int
		require.NoError(t, BindStyledParameterWithOptions("simple", "color", "R,100,G,200,B,150", &dst, BindStyledParameterOptions{
			ParamLocation: ParamLocationPath,
			Required:      true,
		}))
		assert.Equal(t, map[string]int{"R": 100, "G": 200, "B": 150}, dst)
	})

	t.Run("optional, boolean and number properties", func(t *testing.T) {
		type Filter struct {
			Limit  *int     `json:"limit,omitempty"`
			Active bool     `json:"active"`
			Ratio  float64  `json:"ratio"`
			Name   *string  `json:"name,omitempty"`
			Code   string   `json:"code"`
			Max    *float32 `json:"max,omitempty"`
		}
		var dst Filter
		require.NoError(t, BindStyledParameterWithOptions("simple", "filter", "limit=5,active=true,ratio=0.5,name=10,code=007", &dst, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Explode:       true,
			Required:      true,
		}))
		require.NotNil(t, dst.Limit)
		assert.Equal(t, 5, *dst.Limit)
		assert.True(t, dst.Active)
		assert.Equal(t, 0.5, dst.Ratio)
		require.NotNil(t, dst.Name)
		assert.Equal(t, "10", *dst.Name)
		assert.Equal(t, "007", dst.Code)
		assert.Nil(t, dst.Max)
	})

	t.Run("string properties holding JSON syntax", func(t *testing.T) {
		type Note struct {
			Text string `json:"text"`
			Path string `json:"path"`
		}
		var dst Note
		require.NoError(t, BindStyledParameterWithOptions("simple", "note", `text,say "hi",path,C:\tmp`, &dst, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Required:      true,
		}))
		assert.Equal(t, Note{Text: `say "hi"`, Path: `C:\tmp`}, dst)
	})

	t.Run("properties which unmarshal themselves or are tagged string", func(t *testing.T) {
		type Settings struct {
			Level  styledObjectLevel  `json:"level"`
			Quoted styledObjectQuoted `json:"quoted"`
			Count  int                `json:"count,string"`
		}
		var dst Settings
		require.NoError(t, BindStyledParameterWithOptions("simple", "settings", "level,3,quoted,7,count,9", &dst, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
			Required:      true,
		}))
		assert.Equal(t, Settings{Level: 3, Quoted: 7, Count: 9}, dst)
	})

	t.Run("a property that is not a number is still an error", func(t *testing.T) {
		var dst Color
		err := BindStyledParameterWithOptions("simple", "color", "R,red,G,200,B,150", &dst, BindStyledParameterOptions{
			ParamLocation: ParamLocationPath,
			Required:      true,
		})
		assert.Error(t, err)
	})
}

// styledObjectLevel is a number which parses itself from text.
type styledObjectLevel int

func (l *styledObjectLevel) UnmarshalText(text []byte) error {
	n, err := strconv.Atoi(string(text))
	*l = styledObjectLevel(n)
	return err
}

// styledObjectQuoted is a number which unmarshals itself from a JSON string.
type styledObjectQuoted int

func (q *styledObjectQuoted) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	n, err := strconv.Atoi(s)
	*q = styledObjectQuoted(n)
	return err
}

// Edge cases of binding typed properties of a styled object: how a property
// is found, which values count as numbers and booleans, and what stays a
// string.
func TestBindStyledObjectPropertyLookup(t *testing.T) {
	bind := func(t *testing.T, value string, dst any) error {
		t.Helper()
		return BindStyledParameterWithOptions("simple", "p", value, dst, BindStyledParameterOptions{
			ParamLocation: ParamLocationHeader,
		})
	}

	// A client styles an object the way the server binds it.
	t.Run("round trip", func(t *testing.T) {
		type Filter struct {
			Limit  int     `json:"limit"`
			Offset *int64  `json:"offset,omitempty"`
			Active bool    `json:"active"`
			Ratio  float64 `json:"ratio"`
			Name   string  `json:"name"`
		}
		offset := int64(-20)
		want := Filter{Limit: 5, Offset: &offset, Active: true, Ratio: 0.25, Name: "42"}
		for _, style := range []string{"simple", "label", "matrix"} {
			for _, explode := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/explode=%v", style, explode), func(t *testing.T) {
					styled, err := StyleParamWithLocation(style, explode, "filter", ParamLocationPath, want)
					require.NoError(t, err)
					var got Filter
					require.NoError(t, BindStyledParameterWithOptions(style, "filter", styled, &got, BindStyledParameterOptions{
						ParamLocation: ParamLocationPath,
						Explode:       explode,
						Required:      true,
					}))
					assert.Equal(t, want, got)
				})
			}
		}
	})

	t.Run("property names match regardless of case", func(t *testing.T) {
		type Color struct {
			R int `json:"R"`
			G int `json:"G"`
			B int
		}
		var dst Color
		require.NoError(t, bind(t, "r,100,g,200,b,150", &dst))
		assert.Equal(t, Color{R: 100, G: 200, B: 150}, dst)
	})

	t.Run("properties without a destination are ignored", func(t *testing.T) {
		type Obj struct {
			N       int `json:"n"`
			Skipped int `json:"-"`
			hidden  int
		}
		var dst Obj
		require.NoError(t, bind(t, `n,1,unknown,2,Skipped,3,hidden,4,-,5,say "hi",6`, &dst))
		assert.Equal(t, Obj{N: 1}, dst)
		assert.Zero(t, dst.hidden)
	})

	t.Run("number and boolean types", func(t *testing.T) {
		type level int
		type Obj struct {
			Neg   int                `json:"neg"`
			U     uint8              `json:"u"`
			Exp   float64            `json:"exp"`
			F32   float32            `json:"f32"`
			Named level              `json:"named"`
			Flag  *bool              `json:"flag"`
			Level *styledObjectLevel `json:"level"`
		}
		var dst Obj
		require.NoError(t, bind(t, "neg,-5,u,255,exp,1e2,f32,-0.5,named,3,flag,false,level,4", &dst))
		require.NotNil(t, dst.Flag)
		require.NotNil(t, dst.Level)
		flag, lvl := false, styledObjectLevel(4)
		assert.Equal(t, Obj{Neg: -5, U: 255, Exp: 100, F32: -0.5, Named: 3, Flag: &flag, Level: &lvl}, dst)
	})

	t.Run("text which does not fit the property is an error", func(t *testing.T) {
		type Obj struct {
			I  int   `json:"i"`
			I8 int8  `json:"i8"`
			U  uint  `json:"u"`
			B  bool  `json:"b"`
			PB *bool `json:"pb"`
		}
		for _, value := range []string{
			"i,1.5", "i,", "i,null", "i,true", `i,"1"`, "i8,300", "u,-1", "b,yes", "b,", "pb,null", "b,100",
		} {
			var dst Obj
			assert.Error(t, bind(t, value, &dst), value)
		}
	})

	t.Run("maps", func(t *testing.T) {
		const value = "a,100,b,true,c,x"

		var strs map[string]string
		require.NoError(t, bind(t, value, &strs))
		assert.Equal(t, map[string]string{"a": "100", "b": "true", "c": "x"}, strs)

		// With no type to go by, a property stays the text it arrived as.
		var anys map[string]any
		require.NoError(t, bind(t, value, &anys))
		assert.Equal(t, map[string]any{"a": "100", "b": "true", "c": "x"}, anys)

		var bools map[string]bool
		require.NoError(t, bind(t, "a,true,b,false", &bools))
		assert.Equal(t, map[string]bool{"a": true, "b": false}, bools)

		var ptrs map[string]*float64
		require.NoError(t, bind(t, "a,1.5", &ptrs))
		require.NotNil(t, ptrs["a"])
		assert.Equal(t, 1.5, *ptrs["a"])

		var ints map[string]int
		assert.Error(t, bind(t, value, &ints))
	})

	// The shape oapi-codegen generates for an object with additionalProperties:
	// its UnmarshalJSON unmarshals each declared property on its own.
	t.Run("object with generated UnmarshalJSON", func(t *testing.T) {
		var dst styledObjectWithAdditional
		require.NoError(t, bind(t, "count,3,name,7,extra,x", &dst))
		require.NotNil(t, dst.Count)
		require.NotNil(t, dst.Name)
		assert.Equal(t, 3, *dst.Count)
		assert.Equal(t, "7", *dst.Name)
		assert.Equal(t, map[string]string{"extra": "x"}, dst.AdditionalProperties)

		for _, value := range []string{"count,x", "count,1.5,name,7"} {
			var dst styledObjectWithAdditional
			assert.Error(t, bind(t, value, &dst), value)
		}
	})

	// A hand-written UnmarshalJSON was only ever given strings, so it may
	// read nothing else, whatever the types of the fields it fills in.
	t.Run("object which unmarshals itself from strings", func(t *testing.T) {
		var strict styledObjectFromStrings
		require.NoError(t, bind(t, "r,100,g,200", &strict))
		assert.Equal(t, styledObjectFromStrings{R: 100, G: 200}, strict)
		assert.Error(t, bind(t, "r,100,g,green", &strict))

		var lenient styledObjectIgnoringOthers
		require.NoError(t, bind(t, "n,5", &lenient))
		assert.Equal(t, styledObjectIgnoringOthers{N: 5}, lenient)
	})
}

// styledObjectFromStrings has number fields which its UnmarshalJSON reads
// from JSON strings, and it rejects a JSON number.
type styledObjectFromStrings struct {
	R int `json:"r"`
	G int `json:"g"`
}

func (c *styledObjectFromStrings) UnmarshalJSON(data []byte) error {
	var props map[string]string
	if err := json.Unmarshal(data, &props); err != nil {
		return err
	}
	var err error
	if c.R, err = strconv.Atoi(props["r"]); err != nil {
		return err
	}
	c.G, err = strconv.Atoi(props["g"])
	return err
}

// styledObjectIgnoringOthers has a number field which its UnmarshalJSON reads
// from a JSON string, and it skips a JSON number without an error.
type styledObjectIgnoringOthers struct {
	N int `json:"n"`
}

func (o *styledObjectIgnoringOthers) UnmarshalJSON(data []byte) error {
	var props map[string]any
	if err := json.Unmarshal(data, &props); err != nil {
		return err
	}
	if s, ok := props["n"].(string); ok {
		n, err := strconv.Atoi(s)
		if err != nil {
			return err
		}
		o.N = n
	}
	return nil
}

// styledObjectWithAdditional mirrors the code generated for an object schema
// with typed additionalProperties.
type styledObjectWithAdditional struct {
	Count                *int              `json:"count,omitempty"`
	Name                 *string           `json:"name,omitempty"`
	AdditionalProperties map[string]string `json:"-"`
}

func (a *styledObjectWithAdditional) UnmarshalJSON(b []byte) error {
	object := make(map[string]json.RawMessage)
	if err := json.Unmarshal(b, &object); err != nil {
		return err
	}
	if raw, found := object["count"]; found {
		if err := json.Unmarshal(raw, &a.Count); err != nil {
			return fmt.Errorf("error reading 'count': %w", err)
		}
		delete(object, "count")
	}
	if raw, found := object["name"]; found {
		if err := json.Unmarshal(raw, &a.Name); err != nil {
			return fmt.Errorf("error reading 'name': %w", err)
		}
		delete(object, "name")
	}
	if len(object) != 0 {
		a.AdditionalProperties = make(map[string]string)
		for fieldName, fieldBuf := range object {
			var fieldVal string
			if err := json.Unmarshal(fieldBuf, &fieldVal); err != nil {
				return fmt.Errorf("error unmarshaling field %s: %w", fieldName, err)
			}
			a.AdditionalProperties[fieldName] = fieldVal
		}
	}
	return nil
}

// An exploded label separates its parts with '.', which is also an ordinary
// character inside a value: a decimal point, a version, a host name. See
// https://github.com/oapi-codegen/runtime/issues/214
func TestBindExplodedLabelDots(t *testing.T) {
	type Object struct {
		Name    string  `json:"name"`
		Ratio   float64 `json:"ratio"`
		Version string  `json:"version"`
	}
	bind := func(value string, dst any, unescaped bool) error {
		return BindStyledParameterWithOptions("label", "p", value, dst, BindStyledParameterOptions{
			ParamLocation:    ParamLocationPath,
			Explode:          true,
			Required:         true,
			ValueIsUnescaped: unescaped,
		})
	}

	// A router which hands over the raw path keeps %2E apart from '.'.
	t.Run("escaped value", func(t *testing.T) {
		var floats []float64
		require.NoError(t, bind(".1%2E5.2%2E5.3", &floats, false))
		assert.Equal(t, []float64{1.5, 2.5, 3}, floats)

		var strs []string
		require.NoError(t, bind(".a%2eb.c%20d.e%2Cf.100%252E", &strs, false))
		assert.Equal(t, []string{"a.b", "c d", "e,f", "100%2E"}, strs)

		var obj Object
		require.NoError(t, bind(".name=a%2Eb.ratio=0%2E25.version=1%2E2%2E3", &obj, false))
		assert.Equal(t, Object{Name: "a.b", Ratio: 0.25, Version: "1.2.3"}, obj)

		var dict map[string]string
		require.NoError(t, bind(".host=example%2Ecom.port=80", &dict, false))
		assert.Equal(t, map[string]string{"host": "example.com", "port": "80"}, dict)

		// A whole property may be escaped, its '=' included.
		obj = Object{}
		require.NoError(t, bind(".name%3Dx.ratio%3D0%2E5", &obj, false))
		assert.Equal(t, Object{Name: "x", Ratio: 0.5}, obj)

		assert.ErrorContains(t, bind(".a.b%zz", &strs, false), "error unescaping path parameter")
	})

	// A client which follows RFC 6570 sends a '.' inside a value as it is.
	// An object's properties can be told apart all the same, as each one
	// starts with its name and a '='.
	t.Run("object with bare dots", func(t *testing.T) {
		for _, unescaped := range []bool{false, true} {
			var obj Object
			require.NoError(t, bind(".name=x.ratio=0.25.version=1.2.3", &obj, unescaped))
			assert.Equal(t, Object{Name: "x", Ratio: 0.25, Version: "1.2.3"}, obj)

			var dict map[string]string
			require.NoError(t, bind(".host=example.com..port=80", &dict, unescaped))
			assert.Equal(t, map[string]string{"host": "example.com.", "port": "80"}, dict)

			// The first part has no property to belong to.
			assert.ErrorContains(t, bind(".x.name=y", &obj, unescaped), "invalid exploded format")
		}
	})

	// An array's elements can't be told apart once a bare '.' sits inside
	// one, which is all that a router which unescapes the path leaves of a
	// %2E.
	t.Run("array with bare dots", func(t *testing.T) {
		for _, unescaped := range []bool{false, true} {
			var floats []float64
			require.NoError(t, bind(".1.5.2.5", &floats, unescaped))
			assert.Equal(t, []float64{1, 5, 2, 5}, floats)
		}
	})

	// What StyleParamWithLocation writes, as each kind of router hands it to
	// the generated server: the raw path, or the unescaped one.
	t.Run("round trip", func(t *testing.T) {
		routed := func(t *testing.T, value any) (raw, unescaped string) {
			t.Helper()
			styled, err := StyleParamWithLocation("label", true, "p", ParamLocationPath, value)
			require.NoError(t, err)
			u, err := url.Parse("https://example.com/things/" + styled)
			require.NoError(t, err)
			return strings.TrimPrefix(u.EscapedPath(), "/things/"), strings.TrimPrefix(u.Path, "/things/")
		}

		wantFloats := []float64{1.5, -0.25, 3}
		raw, _ := routed(t, wantFloats)
		var floats []float64
		require.NoError(t, bind(raw, &floats, false))
		assert.Equal(t, wantFloats, floats)

		wantStrs := []string{"a.b", "..", "", "100%2E", "c d/e"}
		raw, _ = routed(t, wantStrs)
		var strs []string
		require.NoError(t, bind(raw, &strs, false))
		assert.Equal(t, wantStrs, strs)

		wantObj := Object{Name: "a.b c", Ratio: 0.25, Version: "1.2.3"}
		raw, unescaped := routed(t, wantObj)
		var obj Object
		require.NoError(t, bind(raw, &obj, false))
		assert.Equal(t, wantObj, obj)
		obj = Object{}
		require.NoError(t, bind(unescaped, &obj, true))
		assert.Equal(t, wantObj, obj)
	})
}

// propertyNamesWithURLCharacters are names of object properties, or keys of a
// map, which hold a character that means something in a URL, or that escaping
// has to change.
var propertyNamesWithURLCharacters = []string{
	"a b", "a&b", "a+b", "a%b", "a%20b", "a/b", "a?b", "a#b", "a:b", "a[b]", "$filter", `a"b`, "é",
}

// A property name of a styled object is escaped like the value beside it, so
// it comes back as it was sent, and can't add a parameter or end the query
// string early. Each case serializes a query parameter, parses the query
// string as a server does, and reads the names back.
func TestRoundTripQueryPropertyNames(t *testing.T) {
	// A '=' or a ';' in a name is escaped too. A ',' is left to
	// TestPropertyNameHoldingSeparator: it separates the parts of an object
	// which isn't exploded.
	names := append([]string{"a=b", "a;b"}, propertyNamesWithURLCharacters...)

	style := func(t *testing.T, explode bool, value any) string {
		t.Helper()
		styled, err := StyleParamWithLocation("form", explode, "p", ParamLocationQuery, value)
		require.NoError(t, err)
		u, err := url.Parse("https://example.com/things?" + styled)
		require.NoError(t, err)
		require.Empty(t, u.Fragment, "the name ended the query string in %q", styled)
		return u.RawQuery
	}

	for _, name := range names {
		want := map[string]string{name: "v", "plain": "w"}

		// An exploded object writes each property as a parameter of its own,
		// so the names are the names of the query parameters.
		t.Run("exploded map/"+name, func(t *testing.T) {
			query, err := url.ParseQuery(style(t, true, want))
			require.NoError(t, err)
			assert.Equal(t, url.Values{name: {"v"}, "plain": {"w"}}, query)
		})

		t.Run("map/"+name, func(t *testing.T) {
			query, err := url.ParseQuery(style(t, false, want))
			require.NoError(t, err)
			got := map[string]string{}
			require.NoError(t, BindQueryParameter("form", false, true, "p", query, &got))
			assert.Equal(t, want, got)
		})
	}

	// The names of a struct's fields are escaped the same way. A ',' can't be
	// part of a name in a json tag.
	type Object struct {
		Filter string `json:"$filter"`
		Spaced string `json:"a b&c=d"`
		Plain  string `json:"plain"`
	}
	want := Object{Filter: "f", Spaced: "s", Plain: "w"}

	t.Run("exploded struct", func(t *testing.T) {
		rawQuery := style(t, true, want)
		assert.Equal(t, "%24filter=f&a%20b%26c%3Dd=s&plain=w", rawQuery)

		query, err := url.ParseQuery(rawQuery)
		require.NoError(t, err)
		var got Object
		require.NoError(t, BindQueryParameter("form", true, true, "p", query, &got))
		assert.Equal(t, want, got)

		got = Object{}
		require.NoError(t, BindRawQueryParameter("form", true, true, "p", rawQuery, &got))
		assert.Equal(t, want, got)
	})

	t.Run("struct", func(t *testing.T) {
		rawQuery := style(t, false, want)
		assert.Equal(t, "p=%24filter,f,a%20b%26c%3Dd,s,plain,w", rawQuery)

		query, err := url.ParseQuery(rawQuery)
		require.NoError(t, err)
		var got Object
		require.NoError(t, BindQueryParameter("form", false, true, "p", query, &got))
		assert.Equal(t, want, got)

		got = Object{}
		require.NoError(t, BindRawQueryParameter("form", false, true, "p", rawQuery, &got))
		assert.Equal(t, want, got)
	})
}

// routedPathParameter serializes value as a path parameter, and returns it as
// each kind of router hands it to a generated server: the raw segment, or the
// unescaped one. The parameter has to arrive as the one segment it was sent
// as, with nothing taken for a query string or a fragment.
func routedPathParameter(t *testing.T, style string, explode bool, value any) (raw, unescaped string) {
	t.Helper()
	styled, err := StyleParamWithLocation(style, explode, "p", ParamLocationPath, value)
	require.NoError(t, err)
	u, err := url.Parse("https://example.com/things/" + styled)
	require.NoError(t, err)
	require.Empty(t, u.RawQuery, "the name started a query string in %q", styled)
	require.Empty(t, u.Fragment, "the name started a fragment in %q", styled)
	raw = strings.TrimPrefix(u.EscapedPath(), "/things/")
	require.Equal(t, styled, raw)
	require.NotContains(t, raw, "/", "the name started another segment in %q", styled)
	return raw, strings.TrimPrefix(u.Path, "/things/")
}

// bindRoutedPathParameter binds a path parameter into dest, as a generated
// server does for a router which hands over the segment unescaped, or not.
func bindRoutedPathParameter(style string, explode bool, value string, dest any, unescaped bool) error {
	return BindStyledParameterWithOptions(style, "p", value, dest, BindStyledParameterOptions{
		ParamLocation:    ParamLocationPath,
		Explode:          explode,
		Required:         true,
		ValueIsUnescaped: unescaped,
	})
}

// The same for a path parameter, in every style: a property name comes back
// as it was sent, and can't add a path segment, or start the query string or
// the fragment.
func TestRoundTripPathPropertyNames(t *testing.T) {
	for _, style := range []string{"simple", "label", "matrix"} {
		for _, explode := range []bool{false, true} {
			for _, name := range propertyNamesWithURLCharacters {
				t.Run(fmt.Sprintf("%s/%v/%s", style, explode, name), func(t *testing.T) {
					want := map[string]string{name: "v", "plain": "w"}
					raw, unescaped := routedPathParameter(t, style, explode, want)

					got := map[string]string{}
					require.NoError(t, bindRoutedPathParameter(style, explode, raw, &got, false))
					assert.Equal(t, want, got)

					got = map[string]string{}
					require.NoError(t, bindRoutedPathParameter(style, explode, unescaped, &got, true))
					assert.Equal(t, want, got)
				})
			}
		}
	}
}

// A property name which holds the character that its own style separates
// parts with can't always be told from two parts, however it is escaped: the
// name is unescaped before the parameter is split, by the router or here. This
// pins which names are refused, and which arrive. See "Separators in property
// names" in README.md.
func TestPropertyNameHoldingSeparator(t *testing.T) {
	tests := []struct {
		style   string
		explode bool
		name    string
		// Whether the name binds when the router hands over the raw segment,
		// and when it hands over the unescaped one.
		raw, unescaped bool
	}{
		// A ',' separates the names and values of an object which isn't
		// exploded, and the properties of an exploded simple one.
		{"simple", false, "a,b", false, false},
		{"label", false, "a,b", false, false},
		{"matrix", false, "a,b", false, false},
		{"simple", true, "a,b", false, false},
		{"label", true, "a,b", true, true},
		{"matrix", true, "a,b", true, true},

		// A '=' separates a name from its value in an exploded object. Path
		// escaping leaves it as it is.
		{"simple", true, "a=b", false, false},
		{"label", true, "a=b", false, false},
		{"matrix", true, "a=b", false, false},
		{"simple", false, "a=b", true, true},
		{"label", false, "a=b", true, true},
		{"matrix", false, "a=b", true, true},

		// A ';' separates the properties of an exploded matrix.
		{"matrix", true, "a;b", false, false},
		{"matrix", false, "a;b", true, true},
		{"simple", true, "a;b", true, true},
		{"label", true, "a;b", true, true},

		// A '.' separates the properties of an exploded label, which is split
		// before it is unescaped, so the raw segment still tells %2E apart.
		{"label", true, "a.b", true, false},
		{"label", false, "a.b", true, true},
		{"simple", true, "a.b", true, true},
		{"matrix", true, "a.b", true, true},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%v/%s", tt.style, tt.explode, tt.name), func(t *testing.T) {
			want := map[string]string{tt.name: "v"}
			raw, unescaped := routedPathParameter(t, tt.style, tt.explode, want)

			for _, router := range []struct {
				value     string
				unescaped bool
				binds     bool
			}{{raw, false, tt.raw}, {unescaped, true, tt.unescaped}} {
				got := map[string]string{}
				err := bindRoutedPathParameter(tt.style, tt.explode, router.value, &got, router.unescaped)
				if !router.binds {
					assert.Error(t, err, "unescaped=%v", router.unescaped)
					continue
				}
				require.NoError(t, err, "unescaped=%v", router.unescaped)
				assert.Equal(t, want, got, "unescaped=%v", router.unescaped)
			}
		})
	}

	// The parts of an object stop pairing up as names and values, which is
	// how such a name is refused. Two of them pair up again, as other
	// properties.
	t.Run("simple/false/two names", func(t *testing.T) {
		raw, _ := routedPathParameter(t, "simple", false, map[string]string{"a,b": "v", "c,d": "w"})
		assert.Equal(t, "a%2Cb,v,c%2Cd,w", raw)
		got := map[string]string{}
		require.NoError(t, bindRoutedPathParameter("simple", false, raw, &got, false))
		assert.Equal(t, map[string]string{"a": "b", "v": "c", "d": "w"}, got)
	})

	// A query string is parsed before the parameter is split, so a ',' in a
	// name of a form object which isn't exploded is refused too.
	t.Run("form/false/a,b", func(t *testing.T) {
		styled, err := StyleParamWithLocation("form", false, "p", ParamLocationQuery, map[string]string{"a,b": "v"})
		require.NoError(t, err)
		assert.Equal(t, "p=a%2Cb,v", styled)
		query, err := url.ParseQuery(styled)
		require.NoError(t, err)
		got := map[string]string{}
		assert.Error(t, BindQueryParameter("form", false, true, "p", query, &got))
	})
}

func TestBindRawQueryParameterUnexplodedScalarStruct(t *testing.T) {
	want := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)

	var date types.Date
	require.NoError(t, BindRawQueryParameter("form", false, true, "d", "d=2020-01-02", &date))
	assert.Equal(t, want, date.Time)

	var optionalDate *types.Date
	require.NoError(t, BindRawQueryParameter("form", false, false, "d", "d=2020-01-02", &optionalDate))
	require.NotNil(t, optionalDate)
	assert.Equal(t, want, optionalDate.Time)

	var timestamp time.Time
	require.NoError(t, BindRawQueryParameter("form", false, true, "t", "t=2020-01-02T00%3A00%3A00Z", &timestamp))
	assert.True(t, want.Equal(timestamp))

	type namedTime time.Time
	var named namedTime
	require.NoError(t, BindRawQueryParameter("form", false, true, "t", "t=2020-01-02T00:00:00Z", &named))
	assert.True(t, want.Equal(time.Time(named)))
}

func TestBindStyledParameterTextUnmarshalerPrefix(t *testing.T) {
	want := types.UUID{1}

	for _, style := range []string{"simple", "label", "matrix"} {
		for _, explode := range []bool{false, true} {
			styled, err := StyleParamWithLocation(style, explode, "id", ParamLocationPath, want)
			require.NoError(t, err)

			var got types.UUID
			err = BindStyledParameterWithOptions(style, "id", styled, &got, BindStyledParameterOptions{
				ParamLocation: ParamLocationPath,
				Explode:       explode,
				Required:      true,
			})
			require.NoError(t, err, "%s explode=%t %q", style, explode, styled)
			assert.Equal(t, want, got)
		}
	}
}

// The members of a list in a header may be surrounded by optional whitespace
// (RFC 9110, section 5.6.1), and a proxy, or the recipient, that folds several
// header lines into one joins them with ", ". The whitespace is not part of a
// member. See https://github.com/oapi-codegen/oapi-codegen/issues/994
func TestBindStyledParameterHeaderArrayWhitespace(t *testing.T) {
	header := func(explode bool) BindStyledParameterOptions {
		return BindStyledParameterOptions{ParamLocation: ParamLocationHeader, Explode: explode, Required: true, Type: "array"}
	}

	t.Run("whitespace around the members is dropped", func(t *testing.T) {
		for _, explode := range []bool{false, true} {
			var ints []int
			require.NoError(t, BindStyledParameterWithOptions("simple", "X-Ids", "1, 2 ,\t3", &ints, header(explode)))
			assert.Equal(t, []int{1, 2, 3}, ints)

			var strs []string
			require.NoError(t, BindStyledParameterWithOptions("simple", "X-Tags", "a, b ,\tc", &strs, header(explode)))
			assert.Equal(t, []string{"a", "b", "c"}, strs)
		}
	})

	t.Run("whitespace inside a member is kept", func(t *testing.T) {
		var strs []string
		require.NoError(t, BindStyledParameterWithOptions("simple", "X-Tags", "a b, c\td", &strs, header(false)))
		assert.Equal(t, []string{"a b", "c\td"}, strs)
	})

	t.Run("an empty member stays a member", func(t *testing.T) {
		var strs []string
		require.NoError(t, BindStyledParameterWithOptions("simple", "X-Tags", "a, ,b", &strs, header(false)))
		assert.Equal(t, []string{"a", "", "b"}, strs)
	})

	t.Run("named slice and element types", func(t *testing.T) {
		type id int
		type idList []id
		var ids idList
		require.NoError(t, BindStyledParameterWithOptions("simple", "X-Ids", "1, 2", &ids, header(false)))
		assert.Equal(t, idList{1, 2}, ids)
	})

	t.Run("through the deprecated entry point", func(t *testing.T) {
		var ints []int
		require.NoError(t, BindStyledParameterWithLocation("simple", false, "X-Ids", ParamLocationHeader, "1, 2", &ints))
		assert.Equal(t, []int{1, 2}, ints)
	})

	t.Run("what the client writes binds back", func(t *testing.T) {
		want := []string{"a b", "c"}
		styled, err := StyleParamWithOptions("simple", false, "X-Tags", want, StyleParamOptions{ParamLocation: ParamLocationHeader, Type: "array"})
		require.NoError(t, err)
		var got []string
		require.NoError(t, BindStyledParameterWithOptions("simple", "X-Tags", styled, &got, header(false)))
		assert.Equal(t, want, got)
	})

	// Whitespace is only optional in a header. Everywhere else it is part of
	// the value, as it always has been.
	t.Run("other locations keep the whitespace", func(t *testing.T) {
		for _, location := range []ParamLocation{ParamLocationUndefined, ParamLocationPath, ParamLocationQuery, ParamLocationCookie} {
			var strs []string
			require.NoError(t, BindStyledParameterWithOptions("simple", "tags", "a, b", &strs, BindStyledParameterOptions{
				ParamLocation: location, Required: true, ValueIsUnescaped: true,
			}))
			assert.Equal(t, []string{"a", " b"}, strs, "location %v", location)
		}
	})

	// Only the members of an array are trimmed. The other destinations bind
	// a header as before.
	t.Run("other destinations are unchanged", func(t *testing.T) {
		var s string
		require.NoError(t, BindStyledParameterWithOptions("simple", "X-Name", "a, b", &s, BindStyledParameterOptions{ParamLocation: ParamLocationHeader, Required: true}))
		assert.Equal(t, "a, b", s)

		var m map[string]string
		require.NoError(t, BindStyledParameterWithOptions("simple", "X-Obj", "k, v", &m, BindStyledParameterOptions{ParamLocation: ParamLocationHeader, Required: true}))
		assert.Equal(t, map[string]string{"k": " v"}, m)
	})
}
