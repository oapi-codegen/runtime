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
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStyleParam(t *testing.T) {
	primitive := 5
	primitiveString := "123"
	primitiveStringWithReservedChar := "123;456"
	array := []int{3, 4, 5}
	type TestObject struct {
		FirstName string `json:"firstName"`
		Role      string `json:"role"`
	}
	object := TestObject{
		FirstName: "Alex",
		Role:      "admin",
	}
	dict := map[string]interface{}{}
	dict["firstName"] = "Alex"
	dict["role"] = "admin"

	type AliasedTime time.Time
	ti, _ := time.Parse(time.RFC3339, "2020-01-01T22:00:00+02:00")
	timestamp := AliasedTime(ti)

	type AliasedDate types.Date
	date := AliasedDate{Time: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)}

	type AliasedUUID types.UUID
	aUUID := AliasedUUID(uuid.MustParse("baa07328-452e-40bd-aa2e-fa823ec13605"))

	// ---------------------------- Simple Style -------------------------------

	result, err := StyleParamWithLocation("simple", false, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, "5", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, "5", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "3,4,5", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "3,4,5", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName=Alex,role=admin", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName=Alex,role=admin", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, "2020-01-01", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("simple", true, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "baa07328-452e-40bd-aa2e-fa823ec13605", result)

	// ----------------------------- Label Style -------------------------------

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, ".5", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, ".5", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, ".3,4,5", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, ".3.4.5", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, ".firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, ".firstName=Alex.role=admin", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, ".firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, ".firstName=Alex.role=admin", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, ".2020-01-01", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ".baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ".baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("label", false, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ".baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("label", true, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ".baa07328-452e-40bd-aa2e-fa823ec13605", result)

	// ----------------------------- Matrix Style ------------------------------

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=5", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=5", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=3,4,5", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=3;id=4;id=5", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, ";firstName=Alex;role=admin", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, ";firstName=Alex;role=admin", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=2020-01-01", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("matrix", false, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("matrix", true, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, ";id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	// ------------------------------ Form Style -------------------------------
	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=5", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, primitive)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=5", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, primitiveString)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=123", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, primitiveString)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=123", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, primitiveStringWithReservedChar)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=123%3B456", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, primitiveStringWithReservedChar)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=123%3B456", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=3,4,5", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=3&id=4&id=5", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName=Alex&role=admin", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=firstName,Alex,role,admin", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName=Alex&role=admin", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, &timestamp)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01T22%3A00%3A00%2B02%3A00", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, date)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, &date)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=2020-01-01", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("form", false, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	result, err = StyleParamWithLocation("form", true, "id", ParamLocationQuery, &aUUID)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=baa07328-452e-40bd-aa2e-fa823ec13605", result)

	// ------------------------  spaceDelimited Style --------------------------

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, primitive)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, primitive)
	assert.Error(t, err)

	result, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=3 4 5", result)

	result, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=3&id=4&id=5", result)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, object)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, object)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, dict)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, dict)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, &timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, &timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, &date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, &date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", false, "id", ParamLocationQuery, &aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("spaceDelimited", true, "id", ParamLocationQuery, &aUUID)
	assert.Error(t, err)

	// -------------------------  pipeDelimited Style --------------------------

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, primitive)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, primitive)
	assert.Error(t, err)

	result, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=3|4|5", result)

	result, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id=3&id=4&id=5", result)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, object)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, object)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, dict)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, dict)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, &timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, &timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, &date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, &date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", false, "id", ParamLocationQuery, &aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("pipeDelimited", true, "id", ParamLocationQuery, &aUUID)
	assert.Error(t, err)

	// ---------------------------  deepObject Style ---------------------------
	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, primitive)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, primitive)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, array)
	assert.Error(t, err)

	result, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, array)
	assert.NoError(t, err)
	assert.EqualValues(t, "id[0]=3&id[1]=4&id[2]=5", result)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, object)
	assert.Error(t, err)

	result, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, object)
	assert.NoError(t, err)
	assert.EqualValues(t, "id[firstName]=Alex&id[role]=admin", result)

	result, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, dict)
	assert.NoError(t, err)
	assert.EqualValues(t, "id[firstName]=Alex&id[role]=admin", result)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, &timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, &timestamp)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, &date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, &date)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", false, "id", ParamLocationQuery, &aUUID)
	assert.Error(t, err)

	_, err = StyleParamWithLocation("deepObject", true, "id", ParamLocationQuery, &aUUID)
	assert.Error(t, err)

	// Misc tests
	// Test type aliases
	type StrType string
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, StrType("test"))
	assert.NoError(t, err)
	assert.EqualValues(t, "test", result)

	type IntType int32
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, IntType(7))
	assert.NoError(t, err)
	assert.EqualValues(t, "7", result)

	type UintType uint
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, UintType(9))
	assert.NoError(t, err)
	assert.EqualValues(t, "9", result)

	type Uint8Type uint8
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, Uint8Type(9))
	assert.NoError(t, err)
	assert.EqualValues(t, "9", result)

	type Uint16Type uint16
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, Uint16Type(9))
	assert.NoError(t, err)
	assert.EqualValues(t, "9", result)

	type Uint32Type uint32
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, Uint32Type(9))
	assert.NoError(t, err)
	assert.EqualValues(t, "9", result)

	type Uint64Type uint64
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, Uint64Type(9))
	assert.NoError(t, err)
	assert.EqualValues(t, "9", result)

	type FloatType64 float64
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, FloatType64(7.5))
	assert.NoError(t, err)
	assert.EqualValues(t, "7.5", result)

	type FloatType32 float32
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, FloatType32(1.05))
	assert.NoError(t, err)
	assert.EqualValues(t, "1.05", result)

	uuidValue := uuid.MustParse("c2d07ba4-5106-4eab-bcad-0bd6068dcb1a")
	result, err = StyleParamWithLocation("simple", false, "foo", ParamLocationQuery, types.UUID(uuidValue))
	assert.NoError(t, err)
	assert.EqualValues(t, "c2d07ba4-5106-4eab-bcad-0bd6068dcb1a", result)

	// Test that we handle optional fields
	type TestObject2 struct {
		FirstName *string `json:"firstName"`
		Role      *string `json:"role"`
	}
	name := "Alex"
	role := "admin"
	object2 := TestObject2{
		FirstName: &name,
		Role:      &role,
	}
	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, object2)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName,Alex,role,admin", result)

	// Nullable fields need to be excluded when null
	object2.Role = nil
	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, object2)
	assert.NoError(t, err)
	assert.EqualValues(t, "firstName,Alex", result)

	// Test handling of other known types inside objects
	type testObject3 struct {
		TimeField time.Time  `json:"time_field"`
		DateField types.Date `json:"date_field"`
		UUIDField types.UUID `json:"uuid_field"`
	}
	timeVal := time.Date(1996, time.March, 19, 0, 0, 0, 0, time.UTC)
	dateVal := types.Date{
		Time: timeVal,
	}
	uuidVal := uuid.MustParse("baa07328-452e-40bd-aa2e-fa823ec13605")

	object3 := testObject3{
		TimeField: timeVal,
		DateField: dateVal,
		UUIDField: uuidVal,
	}

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, object3)
	assert.NoError(t, err)
	assert.EqualValues(t, "date_field,1996-03-19,time_field,1996-03-19T00%3A00%3A00Z,uuid_field,baa07328-452e-40bd-aa2e-fa823ec13605", result)

	// Test handling of struct that implement encoding.TextMarshaler
	timeVal = time.Date(1996, time.March, 19, 0, 0, 0, 0, time.UTC)

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, timeVal)
	assert.NoError(t, err)
	assert.EqualValues(t, "1996-03-19T00%3A00%3A00Z", result)

	uuidD := uuid.MustParse("972beb41-e5ea-4b31-a79a-96f4999d8769")

	result, err = StyleParamWithLocation("simple", false, "id", ParamLocationQuery, uuidD)
	assert.NoError(t, err)
	assert.EqualValues(t, "972beb41-e5ea-4b31-a79a-96f4999d8769", result)

}

// TestStyleParam_ByteSlice tests that StyleParamWithLocation correctly handles
// []byte values by base64-encoding them as a single string, rather than treating
// them as a generic slice of uint8 values.
// See: https://github.com/oapi-codegen/runtime/issues/97
func TestStyleParam_ByteSlice(t *testing.T) {
	input := []byte("test")

	tests := []struct {
		name     string
		style    string
		explode  bool
		expected string
	}{
		{"simple/no-explode", "simple", false, "dGVzdA%3D%3D"},
		{"simple/explode", "simple", true, "dGVzdA%3D%3D"},
		{"label/no-explode", "label", false, ".dGVzdA%3D%3D"},
		{"label/explode", "label", true, ".dGVzdA%3D%3D"},
		{"matrix/no-explode", "matrix", false, ";data=dGVzdA%3D%3D"},
		{"matrix/explode", "matrix", true, ";data=dGVzdA%3D%3D"},
		{"form/no-explode", "form", false, "data=dGVzdA%3D%3D"},
		{"form/explode", "form", true, "data=dGVzdA%3D%3D"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := StyleParamWithOptions(tc.style, tc.explode, "data", input, StyleParamOptions{
				ParamLocation: ParamLocationQuery,
				Type:          "string",
				Format:        "byte",
			})
			assert.NoError(t, err)
			assert.EqualValues(t, tc.expected, result)
		})
	}
}

// Issue 37 - https://github.com/oapi-codegen/runtime/issues/37
func TestIssue37(t *testing.T) {
	styles := []string{
		"simple",
		"spaceDelimited",
		"pipeDelimited",
		"deepObject",
		"form",
		"matrix",
		"label",
	}
	values := []struct {
		name  string
		value interface{}
	}{
		{"int", map[string]int{"k1": 1, "k2": 2, "k3": 3}},
		{"string", map[string]string{"k1": "v1", "k2": "v2", "k3": "v3"}},
		{"any", map[string]any{"k1": "v1", "k2": 2, "k3": 3.5}},
	}
	for _, style := range styles {
		for _, value := range values {
			t.Run(fmt.Sprintf("%s %s", value.name, style), func(t *testing.T) {
				_, err := StyleParamWithLocation("form", true, "priority", ParamLocationQuery, value.value)
				assert.NoError(t, err)
			})
		}
	}
}

func TestStyleParamAllowReserved(t *testing.T) {
	opts := func(allowReserved bool) StyleParamOptions {
		return StyleParamOptions{
			ParamLocation: ParamLocationQuery,
			AllowReserved: allowReserved,
		}
	}

	t.Run("primitive with reserved chars", func(t *testing.T) {
		// Semicolons and colons are RFC 3986 reserved characters.
		value := "List(79988552,27056405)"

		result, err := StyleParamWithOptions("form", false, "ids", value, opts(false))
		assert.NoError(t, err)
		assert.EqualValues(t, "ids=List%2879988552%2C27056405%29", result, "reserved chars should be encoded when allowReserved=false")

		result, err = StyleParamWithOptions("form", false, "ids", value, opts(true))
		assert.NoError(t, err)
		assert.EqualValues(t, "ids=List(79988552,27056405)", result, "reserved chars should be preserved when allowReserved=true")
	})

	t.Run("primitive with colons and slashes", func(t *testing.T) {
		value := "2020-01-01T22:00:00+02:00"

		result, err := StyleParamWithOptions("form", false, "ts", value, opts(false))
		assert.NoError(t, err)
		assert.EqualValues(t, "ts=2020-01-01T22%3A00%3A00%2B02%3A00", result)

		result, err = StyleParamWithOptions("form", false, "ts", value, opts(true))
		assert.NoError(t, err)
		assert.EqualValues(t, "ts=2020-01-01T22:00:00+02:00", result)
	})

	t.Run("array with reserved chars in values", func(t *testing.T) {
		values := []string{"a;b", "c:d"}

		result, err := StyleParamWithOptions("form", false, "items", values, opts(false))
		assert.NoError(t, err)
		assert.EqualValues(t, "items=a%3Bb,c%3Ad", result)

		result, err = StyleParamWithOptions("form", false, "items", values, opts(true))
		assert.NoError(t, err)
		assert.EqualValues(t, "items=a;b,c:d", result)
	})

	t.Run("array exploded with reserved chars", func(t *testing.T) {
		values := []string{"a;b", "c:d"}

		result, err := StyleParamWithOptions("form", true, "items", values, opts(false))
		assert.NoError(t, err)
		assert.EqualValues(t, "items=a%3Bb&items=c%3Ad", result)

		result, err = StyleParamWithOptions("form", true, "items", values, opts(true))
		assert.NoError(t, err)
		assert.EqualValues(t, "items=a;b&items=c:d", result)
	})

	t.Run("spaces still encoded with allowReserved", func(t *testing.T) {
		value := "hello world"

		result, err := StyleParamWithOptions("form", false, "q", value, opts(true))
		assert.NoError(t, err)
		assert.EqualValues(t, "q=hello%20world", result, "spaces should still be encoded even with allowReserved=true")
	})

	t.Run("allowReserved has no effect on non-query locations", func(t *testing.T) {
		value := "a;b"

		// Path params should still encode regardless of allowReserved.
		result, err := StyleParamWithOptions("simple", false, "id", value, StyleParamOptions{
			ParamLocation: ParamLocationPath,
			AllowReserved: true,
		})
		assert.NoError(t, err)
		assert.EqualValues(t, "a%3Bb", result, "path params should always encode reserved chars")
	})

	t.Run("zero value preserves existing behavior", func(t *testing.T) {
		value := "123;456"

		// Default (AllowReserved: false) should match existing behavior.
		result, err := StyleParamWithOptions("form", false, "id", value, StyleParamOptions{
			ParamLocation: ParamLocationQuery,
		})
		assert.NoError(t, err)
		assert.EqualValues(t, "id=123%3B456", result)
	})
}

func TestStyleParamNameEncoding(t *testing.T) {
	opts := StyleParamOptions{ParamLocation: ParamLocationQuery}

	t.Run("brackets in param name are encoded for query", func(t *testing.T) {
		result, err := StyleParamWithOptions("form", true, "user_ids[]", []string{"1", "100"}, opts)
		assert.NoError(t, err)
		assert.EqualValues(t, "user_ids%5B%5D=1&user_ids%5B%5D=100", result)
	})

	t.Run("brackets in param name non-exploded", func(t *testing.T) {
		result, err := StyleParamWithOptions("form", false, "user_ids[]", []string{"1", "100"}, opts)
		assert.NoError(t, err)
		assert.EqualValues(t, "user_ids%5B%5D=1,100", result)
	})

	t.Run("brackets in primitive param name", func(t *testing.T) {
		result, err := StyleParamWithOptions("form", false, "filter[name]", "foo", opts)
		assert.NoError(t, err)
		assert.EqualValues(t, "filter%5Bname%5D=foo", result)
	})

	t.Run("simple alphanumeric name unchanged", func(t *testing.T) {
		result, err := StyleParamWithOptions("form", false, "color", "blue", opts)
		assert.NoError(t, err)
		assert.EqualValues(t, "color=blue", result)
	})

	t.Run("path param name not encoded", func(t *testing.T) {
		// Path params use the name in matrix style prefix
		result, err := StyleParamWithOptions("matrix", false, "id", "5", StyleParamOptions{
			ParamLocation: ParamLocationPath,
		})
		assert.NoError(t, err)
		assert.EqualValues(t, ";id=5", result)
	})

	t.Run("deepObject param name is encoded", func(t *testing.T) {
		// MarshalDeepObject percent-encodes the param name so non-identifier
		// names (e.g. those containing reserved URI chars) produce wire-safe
		// output. See issue #131.
		type Obj struct {
			Name string `json:"name"`
		}
		result, err := StyleParamWithOptions("deepObject", true, "filter[]", Obj{Name: "foo"}, opts)
		assert.NoError(t, err)
		assert.EqualValues(t, "filter%5B%5D[name]=foo", result)
	})
}

// TestStyleParamNestedStructError covers issue #52: OpenAPI style-based
// serialization has no defined wire format for nested objects, so styling a
// struct containing another struct must fail with an error that points at
// the 'content: application/json' parameter form instead of a bare
// "unsupported type".
func TestStyleParamNestedStructError(t *testing.T) {
	type Header struct {
		Name string `json:"name"`
	}
	type ParentStruct struct {
		Header Header `json:"header"`
	}

	_, err := StyleParamWithLocation("form", true, "param_id", ParamLocationQuery, ParentStruct{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot serialize nested object of type runtime.Header")
	assert.Contains(t, err.Error(), "content: application/json")
}

// Unexported fields and those tagged `json:"-"` are not part of a styled
// object.
func TestStyleParamSkipsIgnoredFields(t *testing.T) {
	type ignored struct {
		Name     string `json:"name"`
		Internal string `json:"-"`
	}
	value := ignored{Name: "x", Internal: "secret"}

	got, err := StyleParamWithLocation("form", true, "p", ParamLocationQuery, value)
	require.NoError(t, err)
	assert.Equal(t, "name=x", got)

	var bound ignored
	query := url.Values{"name": {"x"}, "-": {"injected"}}
	require.NoError(t, BindQueryParameter("form", true, true, "p", query, &bound))
	assert.Equal(t, ignored{Name: "x"}, bound)

	type unexported struct {
		Name string `json:"name"`
		note string
	}
	got, err = StyleParamWithLocation("simple", false, "p", ParamLocationPath, unexported{Name: "x", note: "n"})
	require.NoError(t, err)
	assert.Equal(t, "name,x", got)
}

// TestStyleParamNestedArrayError covers oapi-codegen issue #2109: like
// nested objects, an array inside a styled object (or inside another array)
// has no defined wire format, so it must fail with an error that points at
// the alternatives instead of a bare "unsupported type". The exception is an
// exploded form object in a query, see TestStyleParamExplodedObjectArrays.
func TestStyleParamNestedArrayError(t *testing.T) {
	type Currency string
	type Request struct {
		ID         string     `json:"id"`
		Currencies []Currency `json:"currencies"`
	}

	const want = "cannot serialize nested array of type []runtime.Currency"

	t.Run("struct field", func(t *testing.T) {
		for _, style := range []string{"form", "simple", "label", "matrix"} {
			for _, explode := range []bool{true, false} {
				if style == "form" && explode {
					continue
				}
				_, err := StyleParamWithLocation(style, explode, "request", ParamLocationQuery, Request{})
				require.Error(t, err, "style %s explode %v", style, explode)
				assert.Contains(t, err.Error(), want)
				assert.Contains(t, err.Error(), "content: application/json")
			}
		}
	})

	t.Run("exploded form outside a query", func(t *testing.T) {
		_, err := StyleParamWithLocation("form", true, "request", ParamLocationCookie, Request{})
		assert.ErrorContains(t, err, want)
	})

	t.Run("map value", func(t *testing.T) {
		_, err := StyleParamWithLocation("form", false, "request", ParamLocationQuery,
			map[string][]Currency{"currencies": {"SEK"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), want)
	})

	t.Run("array of arrays", func(t *testing.T) {
		_, err := StyleParamWithLocation("form", true, "request", ParamLocationQuery,
			[][]Currency{{"SEK"}})
		require.Error(t, err)
		assert.Contains(t, err.Error(), want)
	})

	t.Run("deepObject still serializes arrays", func(t *testing.T) {
		result, err := StyleParamWithLocation("deepObject", true, "request", ParamLocationQuery,
			Request{ID: "x", Currencies: []Currency{"SEK", "EUR"}})
		require.NoError(t, err)
		assert.Equal(t, "request[currencies][0]=SEK&request[currencies][1]=EUR&request[id]=x", result)
	})
}

type stringerSlice []string

func (s stringerSlice) String() string { return strings.Join(s, "|") }

type explodedArraysWithMarshaler struct {
	Tags []string
}

func (e explodedArraysWithMarshaler) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]interface{}{"tags": e.Tags, "limit": 5})
}

// TestStyleParamExplodedObjectArrays covers the client side of oapi-codegen
// issue #476: an array property of an exploded form object repeats its name
// once per element, which is the form the server side binds.
func TestStyleParamExplodedObjectArrays(t *testing.T) {
	type Currency string
	type QueryFilters struct {
		Limit   *int           `json:"limit,omitempty"`
		OrderBy *[]string      `json:"orderBy,omitempty"`
		Codes   []Currency     `json:"codes"`
		Days    *[]types.Date  `json:"days,omitempty"`
		IDs     *[]types.UUID  `json:"ids,omitempty"`
		Joined  *stringerSlice `json:"joined,omitempty"`
		Nested  *[][]string    `json:"nested,omitempty"`
		Null    *[]*string     `json:"null,omitempty"`
		Data    *[]byte        `json:"data,omitempty"`
	}
	limit := 5
	str := "a"
	style := func(value interface{}) (string, error) {
		return StyleParamWithLocation("form", true, "queryFilters", ParamLocationQuery, value)
	}

	for _, tc := range []struct {
		name     string
		value    interface{}
		expected string
	}{
		{"several elements keep their order", QueryFilters{Limit: &limit, OrderBy: &[]string{"foo", "bar"}}, "limit=5&orderBy=foo&orderBy=bar"},
		{"one element", QueryFilters{OrderBy: &[]string{"foo"}}, "orderBy=foo"},
		{"empty arrays are omitted", QueryFilters{Limit: &limit, OrderBy: &[]string{}, Codes: []Currency{}}, "limit=5"},
		{"nothing set", QueryFilters{}, ""},
		{"required array of a named type", QueryFilters{Codes: []Currency{"SEK", "EUR"}}, "codes=SEK&codes=EUR"},
		{"elements are escaped", QueryFilters{OrderBy: &[]string{"createdAt asc", "a,b", "c&d=e"}}, "orderBy=createdAt%20asc&orderBy=a%2Cb&orderBy=c%26d%3De"},
		{"dates", QueryFilters{Days: &[]types.Date{{Time: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}}}, "days=2026-01-02"},
		{"UUIDs", QueryFilters{IDs: &[]types.UUID{{}}}, "ids=00000000-0000-0000-0000-000000000000"},
		{"a Stringer is a single value", QueryFilters{Joined: &stringerSlice{"a", "b"}}, "joined=a%7Cb"},
		{"nullable elements which are set", QueryFilters{Null: &[]*string{&str}}, "null=a"},
		{"map", map[string][]Currency{"codes": {"SEK", "EUR"}}, "codes=SEK&codes=EUR"},
		{"json.Marshaler", explodedArraysWithMarshaler{Tags: []string{"a", "b"}}, "limit=5&tags=a&tags=b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := style(tc.value)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, result)
		})
	}

	t.Run("round trip", func(t *testing.T) {
		in := QueryFilters{
			Limit:   &limit,
			OrderBy: &[]string{"createdAt asc", "a,b", "c&d=e", ""},
			Codes:   []Currency{"SEK"},
			Days:    &[]types.Date{{Time: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}},
		}
		query, err := style(in)
		require.NoError(t, err)

		var out QueryFilters
		require.NoError(t, BindRawQueryParameter("form", true, true, "queryFilters", query, &out))
		assert.Equal(t, in, out)
	})

	t.Run("errors", func(t *testing.T) {
		_, err := style(QueryFilters{Nested: &[][]string{{"a"}}})
		assert.ErrorContains(t, err, "cannot serialize nested array of type []string")
		_, err = style(QueryFilters{Null: &[]*string{&str, nil}})
		assert.ErrorContains(t, err, "cannot serialize null at index 1")
		_, err = style(map[string]interface{}{"a": []interface{}{nil}})
		assert.ErrorContains(t, err, "cannot serialize null at index 0")
		_, err = style(QueryFilters{Data: &[]byte{1}})
		assert.ErrorContains(t, err, "unsupported type")
	})
}

// TestStyleParamByteSliceIsNotUUID covers runtime issue #202: a byte slice
// nested in a styled parameter was taken for a UUID, which panicked unless it
// held 16 bytes and wrote those as a UUID when it did. It has no styled
// serialization, so it is an error like any other nested array.
func TestStyleParamByteSliceIsNotUUID(t *testing.T) {
	type object struct {
		Data []byte `json:"data"`
	}
	for _, data := range [][]byte{[]byte("hi"), []byte("0123456789abcdef")} {
		_, err := StyleParamWithLocation("form", false, "p", ParamLocationQuery, object{Data: data})
		assert.ErrorContains(t, err, "unsupported type []uint8")

		_, err = StyleParamWithLocation("form", true, "p", ParamLocationQuery, [][]byte{data})
		assert.ErrorContains(t, err, "unsupported type []uint8")

		_, err = StyleParamWithLocation("form", false, "p", ParamLocationQuery, map[string][]byte{"k": data})
		assert.ErrorContains(t, err, "unsupported type []uint8")
	}

	// An array which is a UUID still is one.
	id := types.UUID{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	styled, err := StyleParamWithLocation("form", false, "p", ParamLocationQuery, []types.UUID{id})
	require.NoError(t, err)
	assert.Equal(t, "p=6ba7b810-9dad-11d1-80b4-00c04fd430c8", styled)
}

// An exploded label separates its parts with '.', so a '.' inside a value is
// sent as %2E. See https://github.com/oapi-codegen/runtime/issues/214
func TestStyleExplodedLabelDots(t *testing.T) {
	type Object struct {
		Name  string  `json:"name"`
		Ratio float64 `json:"ratio"`
	}
	object := Object{Name: "a.b", Ratio: 0.25}

	tests := []struct {
		name     string
		style    string
		explode  bool
		location ParamLocation
		value    any
		want     string
	}{
		{"float array", "label", true, ParamLocationPath, []float64{1.5, 2.5}, ".1%2E5.2%2E5"},
		{"string array", "label", true, ParamLocationPath, []string{"a.b", "c", "100%2E"}, ".a%2Eb.c.100%252E"},
		{"object", "label", true, ParamLocationPath, object, ".name=a%2Eb.ratio=0%2E25"},
		{"map", "label", true, ParamLocationPath, map[string]any{"host": "example.com", "ratio": 0.5}, ".host=example%2Ecom.ratio=0%2E5"},
		{"array without dots", "label", true, ParamLocationPath, []int{3, 4, 5}, ".3.4.5"},

		// Nothing splits these on '.', so they are written as before.
		{"primitive", "label", true, ParamLocationPath, 0.25, ".0.25"},
		{"array, not exploded", "label", false, ParamLocationPath, []float64{1.5, 2.5}, ".1.5,2.5"},
		{"object, not exploded", "label", false, ParamLocationPath, object, ".name,a.b,ratio,0.25"},
		{"simple array", "simple", true, ParamLocationPath, []float64{1.5, 2.5}, "1.5,2.5"},
		{"matrix array", "matrix", true, ParamLocationPath, []float64{1.5, 2.5}, ";p=1.5;p=2.5"},

		// Only a path is escaped at all for a label.
		{"location undefined", "label", true, ParamLocationUndefined, []float64{1.5, 2.5}, ".1.5.2.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := StyleParamWithLocation(tt.style, tt.explode, "p", tt.location, tt.value)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// Property names, which for a map may be user input, are escaped like the
// values beside them, so that they cannot add or split parameters.
func TestStyleParamEscapesPropertyNames(t *testing.T) {
	value := map[string]string{"a b&c=d": "x"}

	tests := []struct {
		name     string
		style    string
		explode  bool
		location ParamLocation
		want     string
	}{
		{"form query exploded", "form", true, ParamLocationQuery, "a%20b%26c%3Dd=x"},
		{"form query", "form", false, ParamLocationQuery, "p=a%20b%26c%3Dd,x"},
		{"simple path", "simple", false, ParamLocationPath, "a%20b&c=d,x"},
		{"label path", "label", false, ParamLocationPath, ".a%20b&c=d,x"},
		{"matrix path", "matrix", false, ParamLocationPath, ";p=a%20b&c=d,x"},
		{"matrix path exploded", "matrix", true, ParamLocationPath, ";a%20b&c=d=x"},

		// Nothing is escaped in these locations, names or values.
		{"header", "simple", false, ParamLocationHeader, "a b&c=d,x"},
		{"header exploded", "simple", true, ParamLocationHeader, "a b&c=d=x"},
		{"cookie", "simple", false, ParamLocationCookie, "a b&c=d,x"},
		{"location undefined", "form", true, ParamLocationUndefined, "a b&c=d=x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := StyleParamWithLocation(tt.style, tt.explode, "p", tt.location, value)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	got, err := StyleParamWithLocation("label", true, "p", ParamLocationPath, map[string]string{"a.b": "c"})
	require.NoError(t, err)
	assert.Equal(t, ".a%2Eb=c", got)

	// The names of a struct's fields are escaped as map keys are, and
	// allowReserved, which is for values, leaves them escaped.
	type Object struct {
		Filter string `json:"$filter"`
	}
	got, err = StyleParamWithOptions("form", true, "p", Object{Filter: "a/b"}, StyleParamOptions{
		ParamLocation: ParamLocationQuery,
		AllowReserved: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "%24filter=a/b", got)

	// A name which needs no escaping is written as it was before.
	got, err = StyleParamWithLocation("form", true, "p", ParamLocationQuery, map[string]string{"a-b_c.d~e": "x"})
	require.NoError(t, err)
	assert.Equal(t, "a-b_c.d~e=x", got)
}
