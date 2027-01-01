# oapi-codegen/runtime

⚠️ This README may be for the latest development version, which may
contain unreleased changes. Please ensure you're looking at the README for the latest release version.

This package provides helper functions for marshaling and unmarshalling HTTP
parameters in headers, cookies, and query arguments in various formats, as well
as functions for reading and writing form encoded data representing models.

You won't need to use this package directly, since it's imported be the boilerplate
from `oapi-codegen`, however, you do need to use the correct version needed by
the code generator, since it makes assumptions about runtime behavior.

## Parameter Handling

OpenAPI 3.x parameters are characterized by three orthogonal attributes:
**style**, **location**, and **explode**. The serialized form on the wire is
determined by the combination of all three.

### Styles

Parameters come in the following styles (all defined by the OpenAPI 3.x spec):

- **`simple`** — comma-separated values. The default for path and header
  parameters.
- **`label`** — values prefixed with `.`, separated by `.` (explode) or `,`
  (no explode). Path parameters only.
- **`matrix`** — values prefixed with `;name=`, repeated (explode) or
  comma-separated (no explode). Path parameters only.
- **`form`** — `name=value` pairs joined with `&`. The default for query and
  cookie parameters.
- **`spaceDelimited`** — array elements joined by literal spaces (no
  explode); behaves identically to `form` when exploded. Query parameters,
  arrays only.
- **`pipeDelimited`** — array elements joined by literal `|` (no explode);
  behaves identically to `form` when exploded. Query parameters, arrays
  only.
- **`deepObject`** — nested bracket notation, e.g. `name[field]=value`.
  Query parameters, objects only, must be exploded.

### Locations

Each style is only valid in specific parameter locations:

| Location | Allowed styles |
|----------|---------------|
| `path`   | `simple`, `label`, `matrix` |
| `query`  | `form`, `spaceDelimited`, `pipeDelimited`, `deepObject` |
| `header` | `simple` |
| `cookie` | `form` |

### Explode

Each style can be `explode: true` or `explode: false`, which changes how
multi-value parameters (arrays and objects) are packed.

<table>
<thead>
<tr>
<th>Style</th><th>Type</th><th><code>explode: false</code></th><th><code>explode: true</code></th>
</tr>
</thead>
<tbody>
<tr><td rowspan="3"><code>simple</code></td>
  <td>primitive <code>5</code></td><td><code>5</code></td><td><code>5</code></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td><code>3,4,5</code></td><td><code>3,4,5</code></td></tr>
<tr><td>object <code>{role:"admin", firstName:"Alex"}</code></td><td><code>firstName,Alex,role,admin</code></td><td><code>firstName=Alex,role=admin</code></td></tr>

<tr><td rowspan="3"><code>label</code></td>
  <td>primitive <code>5</code></td><td><code>.5</code></td><td><code>.5</code></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td><code>.3,4,5</code></td><td><code>.3.4.5</code></td></tr>
<tr><td>object <code>{role:"admin", firstName:"Alex"}</code></td><td><code>.firstName,Alex,role,admin</code></td><td><code>.firstName=Alex.role=admin</code></td></tr>

<tr><td rowspan="3"><code>matrix</code></td>
  <td>primitive <code>5</code></td><td><code>;id=5</code></td><td><code>;id=5</code></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td><code>;id=3,4,5</code></td><td><code>;id=3;id=4;id=5</code></td></tr>
<tr><td>object <code>{role:"admin", firstName:"Alex"}</code></td><td><code>;id=firstName,Alex,role,admin</code></td><td><code>;firstName=Alex;role=admin</code></td></tr>

<tr><td rowspan="3"><code>form</code></td>
  <td>primitive <code>5</code></td><td><code>id=5</code></td><td><code>id=5</code></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td><code>id=3,4,5</code></td><td><code>id=3&amp;id=4&amp;id=5</code></td></tr>
<tr><td>object <code>{role:"admin", firstName:"Alex"}</code></td><td><code>id=firstName,Alex,role,admin</code></td><td><code>firstName=Alex&amp;role=admin</code></td></tr>

<tr><td rowspan="3"><code>spaceDelimited</code></td>
  <td>primitive</td><td colspan="2"><em>not supported</em></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td><code>id=3 4 5</code></td><td><code>id=3&amp;id=4&amp;id=5</code></td></tr>
<tr><td>object</td><td colspan="2"><em>not supported</em></td></tr>

<tr><td rowspan="3"><code>pipeDelimited</code></td>
  <td>primitive</td><td colspan="2"><em>not supported</em></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td><code>id=3|4|5</code></td><td><code>id=3&amp;id=4&amp;id=5</code></td></tr>
<tr><td>object</td><td colspan="2"><em>not supported</em></td></tr>

<tr><td rowspan="3"><code>deepObject</code></td>
  <td>primitive</td><td colspan="2"><em>not supported</em></td></tr>
<tr><td>array <code>[3,4,5]</code></td><td colspan="2"><code>id[0]=3&amp;id[1]=4&amp;id[2]=5</code> (explode required)</td></tr>
<tr><td>object <code>{role:"admin", firstName:"Alex"}</code></td><td colspan="2"><code>id[firstName]=Alex&amp;id[role]=admin</code> (explode required)</td></tr>
</tbody>
</table>

> The above outputs are shown unescaped for readability. In real use, values
> destined for query parameters are passed through `url.QueryEscape` (or
> `url.PathEscape` for path parameters), so reserved characters and
> non-ASCII bytes are percent-encoded on the wire.

### Parameter Limitations

The OpenAPI 3.x parameter styles are convenient but each has at least one
sharp edge. The list below documents behaviors that surprise users and the
cases where round-tripping is not possible in principle.

#### Encoding

##### Configuring query encoding

By default, spaces in query strings are encoded as `%20`, per RFC 3986. Before
v1.10.0 the default was `+`, following Go's `net/url` (the form-urlencoded
convention used by browsers). That is accepted by most servers, but it is *not*
RFC 3986 compliant — some servers (for example, OData endpoints expecting
`?filter=name%20eq%20'x'`) reject `+` for a space with `400 Bad Request`,
whereas servers that accept `+` also accept `%20`.

Generated clients route all query escaping through the package-level
`DefaultQueryEncoder`, so you can control this behavior. Two encoders ship out
of the box:

- `RFC3986QueryEncoder` — the default; encodes a space as `%20` for strict
  RFC 3986 compliance.
- `NetURLQueryEncoder` — encodes a space as `+`, the default before v1.10.0.

To restore the previous `+` encoding, set the default once during program
initialization (it is not safe to mutate concurrently with in-flight requests,
the same contract as `http.DefaultClient`):

```go
func init() {
    runtime.DefaultQueryEncoder = runtime.NetURLQueryEncoder{}
}
```

You may also supply your own `QueryEncoder` implementation (a single
`EscapeQueryValue` method). The encoder governs query parameter values, names,
and map keys (including `deepObject`); it does **not** affect path escaping or
`application/x-www-form-urlencoded` request bodies, where `+` for a space is the
correct, media-type-defined behavior.

- **Query and path values are percent-encoded.** Reserved characters
  (`&`, `=`, `#`, `?`, etc.) and non-ASCII bytes are escaped via
  `url.QueryEscape` / `url.PathEscape`. Spaces in query values are encoded
  as `%20` (RFC 3986), unless `DefaultQueryEncoder` is changed (see above).
- **Header values are passed through raw.** Per RFC 7230 §3.2.6, header
  field values may contain visible ASCII plus space/tab; bytes ≥ `0x80` are
  `obs-text` and explicitly marked obsolete in RFC 9110. There is no
  generally-agreed mechanism for transporting non-ASCII text in arbitrary
  header values (RFC 8187 covers only header *parameters* like
  `Content-Disposition` `filename*=`). If your spec puts non-ASCII or
  control characters into a header parameter, the wire format is
  RFC-noncompliant and proxies may strip or reject the request.
- **Whitespace around the members of a header array is dropped.** A list in
  a header may have spaces and tabs around its commas (RFC 9110 §5.6.1), and
  several lines of one header are folded into one by joining them with `, `.
  That whitespace separates the members and is not part of them, so a header
  parameter which is an array binds `a, b` as `a` and `b`. A string member
  therefore can't begin or end with a space or a tab; whitespace inside a
  member is kept. Only arrays in a header are trimmed: an object, a single
  value, and an array in any other location bind as they are.

  Before v1.12.0 the whitespace stayed in the member, so `a, b` bound as `a`
  and ` b`, and `1, 2` failed to bind as integers.
- **Cookie values are passed through raw.** Per RFC 6265 §4.1.1, cookie
  values may not contain `CTL`, whitespace, `"`, `,`, `;`, `\`, or any byte
  ≥ `0x80`. Most cookie libraries URL-encode by convention, but this
  package does not — if your spec puts spaces or non-ASCII into a cookie
  parameter, the value will not be RFC 6265-conformant.
- **Property names and map keys are percent-encoded like values.** In a
  query string and in a path, the name of each property of an object, and
  each key of a map, is escaped the way the value beside it is, in every
  style. A name which holds `&`, `#`, `?`, `/` or a space therefore stays one
  name: it can't add a parameter, or end the path or the query string early.
  Header and cookie parameters are written as they are, names and values
  alike.

  Before v1.11.0 only `deepObject` escaped these names, and the other styles
  wrote them as they were. A server which percent-decodes the query string
  and the path reads the same name from both forms, as the `Bind*` functions
  of this package always have. What may differ is the text of the URL, for a
  name which holds anything other than letters, digits, `-`, `.`, `_` and
  `~`: `$filter=x` is now sent as `%24filter=x`, which is also what clients
  generated by `oapi-codegen` before v2.7.0 sent. Code which compares URLs
  byte for byte, such as a recorded fixture or a request matcher in a test,
  has to expect the escaped name. See also
  [Separators in property names](#separators-in-property-names).
- **`allowReserved`** (`StyleParamOptions.AllowReserved`) is a query-only
  option per the OpenAPI 3.x spec, and only applies to *values*, not
  parameter names or map keys.

##### Path parameters declared with `content`

A path parameter can be declared with `content` in place of `schema` and
`style`, for instance as `application/json`. The client then serializes the
value itself, and writes the result into the path. OpenAPI 3.0 does not say
how, so servers differ in what they expect, and this package leaves the choice
to you.

Generated clients pass such a value through `EscapePathContent`, which uses
the package-level `DefaultPathContentEncoder`. Two encoders ship out of the
box:

- `RawPathContentEncoder` — the default; writes the value as it is, which is
  what generated clients have always done. Go encodes a space or a `"` in it
  as it does in any URL, but a `/`, `?`, `#` or `%` in the value is read as
  part of the URL, so such a value does not arrive as it was sent, or makes
  the request fail.
- `PercentPathContentEncoder` — percent-encodes the value as one path segment
  (`url.PathEscape`), so that any value arrives intact. OpenAPI 3.1 and later
  require a `/`, `?` or `#` in the value to be escaped.

To percent-encode, set the default once during program initialization (it is
not safe to mutate concurrently with in-flight requests):

```go
func init() {
    runtime.DefaultPathContentEncoder = runtime.PercentPathContentEncoder{}
}
```

> [!WARNING]
> The server has to percent-decode the path segment before it decodes the
> value. A `,` is sent as `%2C`, so the JSON of any object with two properties
> is different on the wire, and a server which reads the segment as it is
> answers with an error, or reads another value. Check what your server does
> before you change the encoder.

You may also supply your own `PathContentEncoder` implementation (a single
`EscapePathContent` method).

The encoder applies to a value the client serializes, which is one of a JSON
media type. A `content` path parameter of any other media type is a string
that you give the client, and it goes into the path as given. Path parameters
with a `schema` are not affected either: `StyleParamWithOptions` always
percent-encodes those.

#### `deepObject`

- **Bracket notation is structural, not data.** `MarshalDeepObject`
  percent-encodes literal `[` and `]` inside values and map keys as `%5B`
  / `%5D` on the wire. However, once a server calls `url.ParseQuery`, those
  escapes are decoded back to `[` and `]` — at which point a key like
  `p[a[b]]` is ambiguous between `{p: {a: {b: ...}}}` and
  `{p: {"a[b]": ...}}`. `UnmarshalDeepObject` cannot distinguish these
  cases and adopts the same greedy left-to-right parse used by qs (Node),
  Rails `Rack::Utils.parse_nested_query`, and similar libraries: every
  unescaped `[` opens a new nesting level. **Literal `[` and `]` inside
  map keys cannot be round-tripped.** Use a different separator in
  user-supplied keys if this matters to you.
- **OpenAPI 3.x defines `deepObject` only for object schemas.** This
  package extends it to maps and arrays for convenience (arrays are
  numerically indexed: `p[0]`, `p[1]`, …), but other tooling may not
  accept that wire form.
- **An array property is written with indices and read in two forms.**
  OpenAPI does not define how an array inside a `deepObject` is written,
  and tools disagree. `MarshalDeepObject` writes one indexed key per
  element, `p[vals][0]=a&p[vals][1]=b`. `UnmarshalDeepObject` reads that
  form, and also the repeated key that Swagger UI sends,
  `p[vals]=a&p[vals]=b`. A key given once, `p[vals]=a`, is an array of one
  element. The form with empty brackets, `p[vals][]=a`, is not read and
  returns an error.
- **A key given once with the value `null`, or with no value, is an array
  with no elements.** Before v1.11.0 `MarshalDeepObject` wrote
  `p[vals]=null` for a nil slice in a field without `omitempty`, and
  `UnmarshalDeepObject` has to keep reading that as "no elements". An array
  whose only element is the string `null` or the empty string therefore
  cannot be sent as a single repeated key. It binds as text when it is
  indexed (`p[vals][0]=null`, which is what `MarshalDeepObject` writes for
  it) or is one of several values (`p[vals]=null&p[vals]=a`).
- **A nil field is left out.** OpenAPI defines no way to write `null` in a
  `deepObject`, so `MarshalDeepObject` writes nothing for a struct field
  which holds a nil pointer, slice, map or interface, as the other styles
  do. An object whose fields are all nil writes nothing at all, like an
  object with no properties, and a server which requires the parameter
  takes it as missing.

  Before v1.11.0 such a field was written as `p[field]=null` unless it was
  tagged `omitempty`. To restore that, set the package-level variable once
  during program initialization (it is not safe to mutate concurrently with
  in-flight requests):

  ```go
  func init() {
      runtime.MarshalDeepObjectWritesNilFields = true
  }
  ```

  Three things are written as `null` either way, since leaving them out
  would lose more: a nil element of an array, which holds the place of the
  elements after it, a nil value of a map, which is there for its key, and
  whatever a type with its own `MarshalJSON` writes as `null`.
- **`null` is read as a field which is not set.** `UnmarshalDeepObject`
  reads both forms. `p[count]=null` leaves a pointer field nil, and gives a
  slice, a map or a struct with nothing in it. For a field which is not a
  pointer and has no such empty value, a number or a boolean, it is an
  error.
- **A string can not tell `null` from the text `null`.** `p[name]=null`
  binds the four characters to a `string` and to a `*string`, as it always
  has, since that is a value the property can have. A client older than
  v1.11.0 which sends a nil `*string` in a field without `omitempty` is
  therefore read as the string `null`. The same goes for any type whose own
  `Bind` or `UnmarshalText` accepts the text.
- **A nullable property is read as what it wraps, and `null` is its null.**
  A `nullable.Nullable[T]` binds from the input a `T` binds from, a value
  or subscripts. `MarshalDeepObject` writes `p[name]=null` for one which
  holds null, and `UnmarshalDeepObject` reads that back as null, for a
  `Nullable[string]` too: the text `null` cannot be sent to a nullable
  string property. One which is not specified writes nothing, and stays
  unspecified.
- **A `[]byte` property is base64 text.** It is a `type: string, format:
  byte` property, not an array: `p[data]=YWJj` binds the bytes `abc`, and
  text which is not base64 is an error. `null`, which versions before
  v1.11.0 wrote for a nil `[]byte`, is no bytes, so the three bytes `0x9e
  0xe9 0x65`, whose base64 text is `null`, cannot be sent as the whole of
  such a property.
- **The input has to have the shape of the destination.** A value where the
  destination is an object or a map (`p[sub]=x`), and subscripts where it
  is a string, a number or another single value (`p[name][x]=y`), are
  errors. An empty value and `null` stand for nothing, and are accepted for
  an object as they are for an array.
- **A key is a value or the parent of subscripts, not both.** Input such
  as `p[a]=x&p[a][b]=y` asks for `a` to be a string and an object at once.
  `UnmarshalDeepObject` returns an error for it, and for a key that is
  spelled two ways (`p[a]=x&p[[a]]=y`), instead of keeping one of the two.
- **`deepObject` requires `explode: true`.** Non-exploded `deepObject` has
  no well-defined wire format; an error is returned.

#### `label`

- **A `.` inside a value of an exploded `label` is sent as `%2E`.** The
  style separates array elements and object properties with `.`, which is
  also an ordinary character in a value: a decimal point, a version, a host
  name. Path escaping leaves it alone as an unreserved character, so
  `[1.5, 2.5]` would be written as `.1.5.2.5`, which reads as four elements.
  `StyleParam*` writes `.1%2E5.2%2E5` for a path parameter instead, and
  `BindStyledParameterWithOptions` splits an exploded label into its parts
  before it unescapes them.
- **Array elements holding a `.` need the raw path on the server.** A router
  which hands over a path parameter it has already unescaped
  (`BindStyledParameterOptions.ValueIsUnescaped`) has turned `%2E` back into
  `.`, and so has a proxy which normalizes the URL, as RFC 3986 allows for
  an unreserved character. Nothing then tells `1.5` from the two elements
  `1` and `5`, and it binds as the two elements, without an error. A client
  which follows RFC 6570, and so doesn't escape the `.`, gets the same.
- **Object properties bind either way.** Each property starts with its name
  and a `=`, so a part with no `=` is taken as the rest of the value before
  it: `.ratio=0.25.version=1.2.3` binds as two properties, escaped or not.
  Only a value which itself holds a `.` followed by something with a `=` in
  it is misread.
- **Primitives, and labels which aren't exploded, are unaffected.** Neither
  is split on `.`.

#### Separators in property names

- **A property name can't always hold the character which its style
  separates parts with.** The name is percent-encoded (see
  [Encoding](#encoding)), but it is unescaped again, by the router or by this
  package, before the parameter is split into its parts, and an escaped
  separator inside a name then reads as a separator. The same goes for the
  keys of a map. These names don't arrive as they were sent:
  - a `,` in a name of an object which isn't exploded, in any style, or of an
    exploded `simple` object;
  - a `=` in a name of an exploded `simple`, `label` or `matrix` object, which
    path escaping leaves as it is;
  - a `;` in a name of an exploded `matrix` object;
  - a `.` in a name of an exploded `label` object, when the router hands over
    a path parameter it has already unescaped
    (`BindStyledParameterOptions.ValueIsUnescaped`). From the raw path the
    name binds, as a `.` in a value does (see [`label`](#label)).
- **Such a parameter is usually refused, but not always.** The parts of the
  object no longer pair up as names and values, which is an error. Two names
  which each hold the separator can pair up again as other properties, and
  bind as those.
- **Exploded `form` objects in a query string have no such limit.** Each
  property is a query parameter of its own, and its name is read by whatever
  parses the query string.

#### `spaceDelimited` / `pipeDelimited`

- **Array-only.** Per the OpenAPI spec, these styles only apply to arrays
  of primitives. Passing a primitive or object returns an error.
- **Exploded form degenerates to `form`.** When `explode: true`, the
  separator becomes `&` (not space or pipe), so the output is
  byte-identical to `form` exploded. The space/pipe separator only takes
  effect when `explode: false`. This is per the OpenAPI spec, but it
  surprises many users.
- **Unexploded `spaceDelimited` is RFC-fragile.** Literal spaces in a
  query string are tolerated by most parsers but are not RFC 3986-
  conformant; `+` would be the form-urlencoded canonical form for space,
  but `spaceDelimited` is defined to use literal `%20`-equivalent space
  (the value bytes themselves are then encoded normally).

#### Arrays inside styled objects

- **Only exploded `form` query parameters support them.** OpenAPI leaves
  arrays nested in styled objects undefined. An exploded `form` object writes
  each property as a query parameter of its own, so this package writes and
  reads an array property as a top-level exploded array: `{limit: 5, orderBy:
  ["a", "b"]}` is `limit=5&orderBy=a&orderBy=b`. Every other style except
  `deepObject`, which indexes the elements, returns an error.
- **An empty array can not be told from an absent one**, since neither writes
  anything. A null element is an error.

#### Type-conversion edge cases

- **`null`** has no representation in a query parameter, so a nil struct
  field is left out of `deepObject` output, as it is in the other styles. A
  nil array element or map value is still written as the literal string
  `null`. See [`deepObject`](#deepobject).
- **`time.Time` and `types.Date`** are formatted via RFC 3339 and
  `2006-01-02` respectively when used as primitives in any style. If you
  want a different format, wrap the field in a type that implements
  `encoding.TextMarshaler`.
- **`types.UUID`** stringifies to the canonical hyphenated 36-character
  form; query/path location escaping is a no-op (UUIDs are in the
  unreserved set).
- **`json.Marshaler` is consulted for structs**, then the result is
  re-decoded with `UseNumber()` and re-styled. Numbers therefore retain
  their original precision, but the round-trip through JSON means struct
  field tags are honored (not raw Go field names).


## Request body binding

`BindJSONBody` is what strict net/http servers generated by `oapi-codegen` call
to decode a JSON request body. When the request has passed through a validation
middleware built on kin-openapi's `openapi3filter` with
`Options.KeepValidatedValue` set (for example
`nethttp-middleware.OapiRequestValidatorWithOptions`), the body carries the
value the validator decoded and validated, and `BindJSONBody` binds that value
into the request struct with `BindJSONValue` instead of decoding the body a
second time.

Binding follows `encoding/json`'s rules (struct tags, embedded structs,
`json.Unmarshaler` / `encoding.TextUnmarshaler`, base64 for `[]byte`, `float64`
for `any`), with one deliberate difference: object member names are matched to
struct fields **exactly**, whereas `encoding/json` matches them
case-insensitively. This closes the gap where `{"role":"user","ROLE":"admin"}`
validates as `role: user` but a second `encoding/json` decode binds
`Role: "admin"`.

Without a validated value, or when the value cannot be bound into the
destination type, `BindJSONBody` decodes the body with `encoding/json` exactly
as before, so error responses are unchanged.

### Form bodies

`MarshalForm` and `BindForm` write and read `application/x-www-form-urlencoded`
bodies. An array is written with indexed keys (`topic[0]=a&topic[1]=b`) and an
object or a map with bracketed ones (`filter[role]=admin`), unless the
property's encoding says otherwise.

A time, a date, a UUID, or a type which implements `encoding.TextMarshaler` is
a single value, whatever Go type it is made of: a `net.IP` is `ip=192.0.2.1`.
Before v1.10.0 `MarshalForm` did not ask a type for its text, and wrote a
`net.IP` as the array of bytes `ip[0]=192&ip[1]=0&ip[2]=2&ip[3]=1`. `BindForm`
reads both, but a server on an older version of this package only reads the
second. To keep sending that, set this once during program initialization (it
is not safe to mutate concurrently with in-flight requests):

```go
func init() {
    runtime.MarshalFormIgnoresTextMarshaler = true
}
```

With it set, a self-marshaling struct is written as its exported fields, or
not at all if it has none. Times, dates and UUIDs are single values either way,
and so is anything under a property whose encoding declares a style.

### Arrays in form bodies

`BindForm` accepts the elements of an array by index (`topic[0]=a&topic[1]=b`),
by repeating a key (`topic=a&topic=b`) or, where an encoding says so, in one
delimited value (`topic=a,b`).

Indexes have to run from `0` without a gap. `topic[0]=a&topic[2]=c` is an
error, rather than an array with an empty element in the middle. An array is
as long as its highest index says, so this keeps what a request can make the
server allocate in proportion to what it sends.

Before v1.10.0 a gap was accepted, and the elements a form did not name were
left empty. To accept such forms again, set this once during program
initialization (it is not safe to mutate concurrently with in-flight
requests):

```go
func init() {
    runtime.BindFormAllowsArrayGaps = true
}
```

> [!WARNING]
> With this set, a request decides how much memory the server allocates. The
> 20-byte body `topic[4000000]=a` allocates four million elements, and a larger
> index allocates more, until the process runs out of memory. Anyone who can
> send a form body can do that. Set it only where every client is trusted, or
> where something in front of `BindForm` has already refused such a form.
