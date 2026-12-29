package types_test

import (
	"testing"

	"github.com/oapi-codegen/nullable"
	"github.com/oapi-codegen/runtime/types"
)

func TestNullableAlias(t *testing.T) {
	var value types.Nullable[string] = nullable.NewNullableWithValue("example")
	var original nullable.Nullable[string] = value

	got, err := original.Get()
	if err != nil || got != "example" {
		t.Fatalf("Get() = (%q, %v), want (%q, nil)", got, err, "example")
	}
}
