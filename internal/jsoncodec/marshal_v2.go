//go:build goexperiment.jsonv2 && go1.27 && !go1.28

package jsoncodec

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"sync"
)

// In Go 1.27 json.Marshal is encoding/json/v2's Marshal with
// json.DefaultOptionsV1, and the v2 Marshal encodes into a pooled encoder
// buffer. The pool drops a large buffer that keeps coming back nearly empty. A
// value whose MarshalJSON methods call json.Marshal, as the types in
// runtime/types do through this package, takes the large buffer for the nested
// call, returns it nearly empty, and so burns its strikes: after a few such
// calls the outer Marshal regrows a buffer from 64 bytes on every call, and
// allocates about twice the output, or more.
//
// Encoding into a buffer owned by this package keeps the nested calls off that
// pool. The output is the one of json.Marshal, errors included: the options are
// the same.
//
// The constraint of this file must stay the negation of marshal_std.go's, and
// go1.28 is there to be revisited: Go 1.28 may fix the pool.

// maxPooledCap is the largest buffer returned to the pool. A larger one is left
// to the garbage collector, so that one big value doesn't pin memory. A pooled
// buffer stays until the garbage collector clears the pool, so a program holds
// at most this much for each buffer that concurrent and nested calls have in
// use. The limit is high on purpose: with a lower one, an output that outgrows
// it is grown from empty on every call and allocates several times what
// json.Marshal does (3 MB against 0.6 MB for a 600 KB string, at 512 KiB).
const maxPooledCap = 8 << 20 // 8 MiB

var bufPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

func marshalDefault(v any) ([]byte, error) {
	buf := bufPool.Get().(*bytes.Buffer)
	buf.Reset()
	defer release(buf)

	if err := jsonv2.MarshalWrite(buf, v, json.DefaultOptionsV1()); err != nil {
		return nil, err
	}

	return bytes.Clone(buf.Bytes()), nil
}

func release(buf *bytes.Buffer) {
	if buf.Cap() <= maxPooledCap {
		bufPool.Put(buf)
	}
}
