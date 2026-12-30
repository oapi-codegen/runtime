//go:build !goexperiment.jsonv2 || !go1.27 || go1.28

package jsoncodec

import "encoding/json"

// marshalDefault is json.Marshal. The constraint of this file must stay the
// negation of marshal_v2.go's.
func marshalDefault(v any) ([]byte, error) { return json.Marshal(v) }
