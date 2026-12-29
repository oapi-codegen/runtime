package types

import "github.com/oapi-codegen/nullable"

// Nullable represents a value that can be absent, explicitly null, or present.
type Nullable[T any] = nullable.Nullable[T]
