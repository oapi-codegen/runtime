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
	"net/url"
	"strings"
)

// QueryEncoder escapes values destined for a URL query string. It governs
// query parameter values, names, and map keys; it does NOT affect path
// escaping or application/x-www-form-urlencoded request bodies, where encoding
// a space as '+' is the correct, media-type-defined behavior.
//
// Names and map keys are escaped as values with allowReserved=false, since
// allowReserved applies only to values per the OpenAPI spec.
//
// Generated clients route all query escaping through DefaultQueryEncoder.
// Provide a custom implementation, or use one of the built-ins
// (NetURLQueryEncoder, RFC3986QueryEncoder), to control how query strings are
// encoded on the wire.
type QueryEncoder interface {
	// EscapeQueryValue escapes a query parameter value. When allowReserved is
	// true, RFC 3986 reserved characters are left unencoded, per OpenAPI's
	// allowReserved option (which applies to values only).
	EscapeQueryValue(value string, allowReserved bool) string
}

// NetURLQueryEncoder preserves Go's net/url behavior, encoding a space as '+'.
// This matches the application/x-www-form-urlencoded convention that browsers
// use for HTML forms. It was the default encoder before v1.10.0. Note that
// many, but not all, servers accept '+' as a space; set
// runtime.DefaultQueryEncoder to a NetURLQueryEncoder to restore the old
// behavior.
type NetURLQueryEncoder struct{}

func (NetURLQueryEncoder) EscapeQueryValue(value string, allowReserved bool) string {
	if allowReserved {
		// The allowReserved encoding is already RFC 3986 compliant (space is
		// encoded as %20), so it is identical for both built-in encoders.
		return escapeQueryAllowReserved(value)
	}
	return url.QueryEscape(value)
}

// RFC3986QueryEncoder encodes a space as %20 rather than '+', for strict RFC
// 3986 compliance. Some servers (for example, OData endpoints that expect
// filters such as ?filter=name%20eq%20'x') reject '+'-encoded spaces with 400
// Bad Request, while servers that accept '+' as a space also accept %20. It is
// the default encoder.
//
// The +->%20 rewrite is lossless: url.QueryEscape encodes a literal '+' in the
// input as %2B, so any '+' remaining in its output can only be a space.
type RFC3986QueryEncoder struct{}

func (RFC3986QueryEncoder) EscapeQueryValue(value string, allowReserved bool) string {
	if allowReserved {
		return escapeQueryAllowReserved(value)
	}
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

// DefaultQueryEncoder is the QueryEncoder used by all generated clients to
// escape query parameters. It defaults to RFC3986QueryEncoder; before v1.10.0
// the default was NetURLQueryEncoder. Set it once during program
// initialization; like http.DefaultClient, it is not safe to mutate
// concurrently with in-flight requests.
var DefaultQueryEncoder QueryEncoder = RFC3986QueryEncoder{}

// PathContentEncoder escapes the value of a path parameter which is declared
// with `content` instead of `schema`, after the client has serialized it and
// before it becomes a segment of the URL path. For a JSON media type the value
// is the JSON text.
//
// OpenAPI 3.0 does not say how such a value is written into a path, so what a
// server expects differs from one API to the next, and the choice is left to
// the application. Use one of the built-ins (RawPathContentEncoder,
// PercentPathContentEncoder) or provide an implementation of your own.
//
// It does not govern path parameters declared with a `schema` and a `style`:
// StyleParamWithOptions always percent-encodes those.
type PathContentEncoder interface {
	// EscapePathContent returns value as it is to be written into the path.
	EscapePathContent(value string) string
}

// RawPathContentEncoder writes the value into the path as it is. It is the
// default, and what generated clients have always done.
//
// Go then encodes the URL as it does any other: a space becomes %20 and a
// double quote %22. The characters which mean something in a URL are not
// touched, so a value holding one does not arrive as it was sent: '/' starts
// another path segment, '?' starts the query, '#' starts the fragment, and a
// '%' is read as the start of an escape.
type RawPathContentEncoder struct{}

func (RawPathContentEncoder) EscapePathContent(value string) string {
	return value
}

// PercentPathContentEncoder percent-encodes the value as one path segment,
// with url.PathEscape, so that any value arrives as it was sent. OpenAPI 3.1
// and later require a '/', '?' or '#' in the value of a path parameter to be
// escaped.
//
// The server has to percent-decode the segment before it decodes the value.
// One which reads the segment as it is on the wire refuses the request, or
// reads another value: a ',' is sent as %2C, so the JSON of any object with
// two properties is affected. Use this encoder where the server is known to
// decode.
type PercentPathContentEncoder struct{}

func (PercentPathContentEncoder) EscapePathContent(value string) string {
	return url.PathEscape(value)
}

// DefaultPathContentEncoder is the PathContentEncoder which generated clients
// use, through EscapePathContent. It defaults to RawPathContentEncoder. Like
// DefaultQueryEncoder, set it once during program initialization; it is not
// safe to mutate concurrently with in-flight requests.
var DefaultPathContentEncoder PathContentEncoder = RawPathContentEncoder{}

// EscapePathContent escapes the serialized value of a path parameter declared
// with `content`, with DefaultPathContentEncoder. Generated clients call it
// for a value they have serialized themselves, which is one of a JSON media
// type. A value of any other media type is a string the caller supplies, and
// is written into the path as given.
func EscapePathContent(value string) string {
	return DefaultPathContentEncoder.EscapePathContent(value)
}
