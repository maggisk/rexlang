# Auto-Derive Spec — Show, Eq, Ord, Encode, Decode

Status: **accepted**. Show, Eq and Ord are step 4a of `revival-plan.md`, Encode and
Decode step 4b. Parts that are only about those two are marked *(step 4b)*. They were
written before the owner decided that impls are chosen from types (plan, section 6), so
step 4b updates them first.

## 1. Summary

The compiler derives impls of five traits for every type that can have them, with no
opt-in and no `deriving` keyword:

| Trait | Method | Derived for |
|---|---|---|
| `Show` | `show : a -> String` | every type that is declared, and tuples |
| `Eq` | `eq : a -> a -> Bool` | the same, unless a value can contain a function or something from the host language |
| `Ord` | `compare : a -> a -> Ordering` | as `Eq` |
| `Encode` *(step 4b)* | `encode : a -> Json` | as `Eq` |
| `Decode` *(step 4b)* | `decoder : Decoder a` | as `Eq`, see also §4.7 |

A derived impl is an impl like any other. Which one a use has follows from the types when
the program is compiled, and nothing looks at values to find out. Operators, `"${...}"`,
`print` and `println` use the impls too (§4.9), so a program shows and compares a type in
one way only.

Users never write impls to get this. A hand-written `impl` takes the place of the derived
one (§4.6).

## 2. Goals and non-goals

Goals:

- `"${anyValue}"`, `==`, `<` and `sort` work for types of one's own, the same on both
  targets.
- *(step 4b)* No hand-written `repoToJson`, and no decoders that match on `JObj` in
  application code. For every type `T` that can be encoded and value `x : T`,
  `Type:decode (encodeString x) == Ok x`. The JSON is the same on both targets.

Non-goals:

- User-defined derivation or metaprogramming. The derived set is fixed at five.
- Schema evolution/migration tooling beyond the lenient decode rules in §5.

## 3. What an impl needs

A derived impl needs of the type parameters what its body uses: `Show (Box a)` needs
`Show a` for `type Box a = Box a`, and nothing for `type Tag a = Tag Int`. That is worked
out like for hand-written impls, also for types that use each other, and for a parameter
that is used at another type (`type Nested a = Flat a | Nest (Nested [a])`).

## 4. Surface design

### 4.1 Traits

`Show`, `Eq` and `Ord` are in the Prelude. *(step 4b)* In `Std:Json`:

```rex
export trait Encode a where
    encode : a -> Json

-- Convenience: encode straight to a JSON string.
export
encodeString : Encode a => a -> String
encodeString x = stringify (encode x)
```

In `Std:Json.Decode`:

```rex
export trait Decode a where
    decoder : Decoder a
```

Written by hand are only the impls of Show, Eq and Ord for numbers, `String`, `Bool`, `()`,
lists and `Map`, which are about what is in a map and not about its tree, and `Show` for
`Instant` and `Duration`. All others are derived, also those for tuples of any size,
`Ordering`, `Maybe`, `Result` and `Weekday`.

### 4.2 Trait methods

`show x`, `eq x y`, `compare x y` and `encode x` work on every type that has an impl,
derived or not. A function that calls them for a type that its callers choose has a
constraint: `describe : Show a => a -> String`.

*(step 4b)* A bare `decoder` is fine wherever something decides the type, such as a
signature or how the result is used. If nothing decides it, the error asks for a
signature or `Card:decoder`.

### 4.3 `Type:member` — static member access

An expression: `PascalCaseIdent ':' lowercaseIdent`, written without whitespace.

```rex
Card:show card                   -- Card -> String
Card:encode card                 -- Card -> Json                (step 4b)
Card:decode body                 -- String -> Result Card DecodeError
Card:decoder                     -- Decoder Card
```

Resolution: `T:m` resolves to the impl of method `m` for type `T` — derived or
hand-written — selected **at compile time**. `T` must be a type name in scope.
If two traits in scope both define a method `m` with an impl for `T`, it is a
compile error naming both traits (expected to be rare; no disambiguation
syntax in v1). A hand-written impl comes before a derived one, so a trait of one's own can
have a method called `show` too.

*(step 4b)* Special member: `T:decode` is generated sugar for
`Std:Json.Decode.decodeString T:decoder`, with type
`String -> Result T DecodeError`.

`T:m` is a first-class value — it can be passed to higher-order functions
(`Http.expectJson Card:decoder GotCard`).

Grammar disambiguation (all existing uses of `:` survive unchanged):

| Form | Shape | Meaning |
|---|---|---|
| `lower:Pascal` | import position | package:Module (`tearex:Html`) |
| `Pascal:Pascal` | import position | namespace:Module (`Std:List`) |
| `Pascal:lower` | expression position | type member |
| `lower : Type` | declaration, spaced | type annotation |

Annotation heads are lowercase and `:` is spaced (enforced at parse time), so
there is no ambiguity even before considering whitespace. Lexer/parser: in
`parseAtom`, an uppercase ident immediately followed (no whitespace, same
line) by `:` and a lowercase ident produces `ast.TypeMember{TypeName, Member,
Line}`.

`Module.member` (uppercase `.`, existing `DotAccess`) is unaffected. A module
`Card` and a type `Card` coexist: `Card.helper` is the module function,
`Card:decode` is the type member.

### 4.4 Generated decode signatures *(step 4b)*

For a monomorphic type `T`:

```rex
T:decoder : Decoder T
T:decode  : String -> Result T DecodeError
```

(`Decoder` and `DecodeError` are the existing `Std:Json.Decode` types;
`Decoder a = Decoder (Json -> Result a DecodeError)`. Using a `T:` form makes
the compiler propagate these type defs as if `Std:Json.Decode` were imported;
the user imports `Std:Json.Decode` explicitly only when referencing the types
by name, e.g. in annotations.)

### 4.5 Parametric types *(step 4b)*

Generated members of parametric types take the element functions explicitly —
this is deliberate, visible dictionary passing and the entire library-author
story:

```rex
Maybe:encode  : (a -> Json) -> Maybe a -> Json
Maybe:decoder : Decoder a -> Decoder (Maybe a)
List:decoder  : Decoder a -> Decoder (List a)
Map:decoder   : Ord k => Decoder k -> Decoder v -> Decoder (Map k v)

-- decode a List Card from a string:
decodeString (List:decoder Card:decoder) body
```

Note this explicit composition is needed only when the *top-level* decoded
type is parametric. `Card:decoder` for a record containing lists, Maybes, and
nested records composes everything internally.

For uniformity, primitives also get members, aliasing the existing
combinators: `Int:decoder = int`, `String:decoder = string`, `Bool:decoder =
bool`, `Float:decoder = float`, and corresponding `Int:encode` etc.

Tuples are supported *inside* derived structures (the generator emits internal
anonymous coders) but have no standalone `Type:` form in v1 — use
`Json.Decode` combinators for a top-level tuple.

### 4.6 Overriding

A hand-written impl takes the place of the derived one:

```rex
impl Show Card where
    show c = "#" ++ show c.id

impl Encode Card where                            -- (step 4b)
    encode c = JObj [("id", JNum (toFloat c.id))]
```

`Card:show`, `"${card}"` and the derived impls of types that contain a `Card` then use it.

An impl of one of these traits for a type can only be in the module of the type. Anywhere
else it is an error that says where to write it: the code in that module could already use
the derived one, and then one program would show a type in two ways. An impl of
`Show`, `Eq` or `Ord` for a built-in type or a tuple is an error for the same reason.
Impls of other traits can also be in the module of the trait.

In an impl of `Eq` for a type, `==` on two values of that type is the impl itself, so it has
to compare what is in them. `eq a b` that gets to `a == b` would never end, so that is an error,
also in a branch or an arm. What stands in a function inside of the method does not count, because
that may never run. The same goes for `<` and the like in an impl of `Ord`, and in one of `Show` for
`"${x}"`, `toString x`, `print x` and `println x`.

### 4.7 Opaque types

For `export opaque type T = ...`:

- **`Show` / `Eq` / `Ord` / `Encode`**: derived and usable everywhere, including by
  importers. Yes, `show`/`encode` reveal the internal representation — same
  tradeoff as Elm's `Debug.toString`. A module that must hide internals writes an
  impl (§4.6).
- **`Decode`** *(step 4b)*: the derived impl is usable only **within the defining module**
  (directly or as part of a containing type's derived decoder). Outside it,
  any type embedding `T` is not decodable, and `T:decoder` is an error:

  ```
  Email is opaque — its derived decoder would bypass the module's smart
  constructors. Define `impl Decode Email` in module Email to allow decoding.
  ```

  A hand-written `impl Decode T` in the defining module propagates to
  importers like any impl (the author opted in and can validate inside the
  decoder).

Rationale: decoding *constructs* values, so an exported derived decoder would
break every invariant smart constructors protect. Encode/show only read.

### 4.8 Which types have an impl

| A value contains | Show | Eq, Ord | Encode, Decode *(step 4b)* |
|---|---|---|---|
| only data (incl. recursive) | ✓ | ✓ | ✓ |
| a function | ✓ (`<function>`) | ✗ | ✗ |
| something of an external type (`Pid`, `JsRef`, `Conn`, own ones) | ✓ (`<Pid>`: the name of the type) | ✗ | ✗ |

What counts is the impls, so a type that contains another one with a hand-written impl is
fine, whatever that contains.

**Functions.** A function has no `Show` impl, so `show f`, `show [f]` and `"${f}"` are
errors. In the derived `Show` of a type, a field that is or contains a function shows as
`<function>`: `Just <function>`, `[<function>, <function>]`. If a function only
gets into a value as a type argument, as in `show (Box f)` with `type Box a = Box a`, it
is an error like `show f`.

**External types** have an impl of `Show`, so `show pid` is fine, and a module can write
impls for its own ones.

A use of an impl that a type does not have is a compile error. It names the field and the
reason, shows the way if that is deeper, and says what to do. It does not show what is in an
opaque type of another module:

```
Config has no Eq, because its field onClick is a function. Write an impl of Eq for
Config, or compare something else

App has no Eq, because its field config contains a function: App -> Config -> onClick. ...
```

`Std:DateTime` ships hand-written impls of `Encode` and `Decode` for `Instant` and
`Duration` (milliseconds as a JSON number) so timestamps in records are serializable
despite being opaque. *(step 4b)*

### 4.9 What the impls do, and what uses them

**Show.** `Card { id = 1, title = x }`. A constructor with its arguments: `Rgb 1 2 3`,
`Just Card { id = 1 }`, without parentheses around arguments. Tuples as `(1, x)`. Strings
stand there without quotes.

**Eq.** The same constructor with equal arguments.

**Ord.** Constructors in the order in which they are declared, then their arguments from
left to right. Records field by field, in the order in which they are declared. Tuples from
left to right.

**Operators.** `==` and `!=` need `Eq`, and `<`, `>`, `<=` and `>=` need `Ord`, for the type
of the operands. They always mean the traits of the Prelude, also in a module that has a
trait called `Eq` itself. `x < y` is true if `compare x y` is `LT`, `x <= y` if it is not
`GT`, and so on. Numbers and strings (and for `==` and `!=`, `Bool`) are compared directly,
with the same result, except that a `Float` that is NaN is neither smaller nor larger than
another one nor equal to it, not even to itself. `compare` has to put it somewhere: it is equal
to itself and comes last. So that is what `<` says about two lists with NaN in them, or in a
function for any type with `Ord`. This goes by the type that the function has, also for a local one:
in `let less a b = a < b` it does not matter which types `less` is used with.

**Interpolation.** `"${x}"` inserts a `String` as it is, and anything else as `show x`.

**`print` and `println`** have the type `Show a => a -> a`. They write `show x` and return `x`.

A long value must not need more stack than it has to. In `type L = End | More Int L`, the
last argument of a constructor has the type itself. Then `eq`, `compare` and `show` are
loops, and `show` takes time that grows with the length of the text, for every shape of a
value that contains its own type directly.

## 5. Wire format *(step 4b)*

Settled here and frozen — both backends must produce byte-identical
`encodeString` output for the same value.

| Rex value | JSON |
|---|---|
| `Int` | number (see precision note) |
| `Float` | number |
| `String` | string |
| `Bool` | true / false |
| `()` | null |
| `List a` | array |
| tuple | fixed-length array `[a, b]` |
| record | bare object, fields in declaration order: `{"id": 1, "title": "x"}` |
| ADT, no payload | `{"$tag": "Todo"}` |
| ADT, payloads | `{"$tag": "Just", "0": 42}` — positional string keys |
| `Map k v` | array of `[k, v]` pairs |

Rules:

- **`$tag`** is reserved; a record field named `$tag` is impossible (field
  names are lowercase idents), so no collision exists.
- **Records carry no `$tag`.** The decoder knows the target type statically;
  bare objects interop cleanly with external consumers and JS clients.
- **Maybe-typed record fields** get the idiomatic JSON treatment:
  - encode: `Nothing` → key omitted; `Just x` → `"key": <x>` (unwrapped).
  - decode: key absent **or** `null` → `Nothing`; present → `Just <value>`.
  - This is the schema-evolution story: adding a `Maybe` field to a record
    keeps old stored JSON decodable.
  - Exception: a field of type `Maybe (Maybe a)` (or deeper) uses the plain
    `$tag` encoding for the *inner* Maybe — the unwrapping rule applies one
    level only, so `Just Nothing` and `Nothing` stay distinguishable.
  - Everywhere else (list elements, tuple slots, ADT payloads, top level),
    `Maybe` uses the ordinary `$tag` form.
- **Decode is lenient on objects**: unknown fields ignored (forward compat),
  field order irrelevant. Missing non-Maybe field → `DecodeError` with path.
  Unknown `$tag` → `DecodeError` listing expected tags.
- **Int precision**: `Json` carries numbers as `Float`, so `Int` round-trips
  exactly only within ±2^53. Decoding a fractional number into `Int` is a
  `DecodeError`. Document the limit; do not silently truncate.

## 6. In the compiler

- The types of a program only depend on which impls there are, and every type has
  one or cannot have one. So the checker finds the derived impl of a type when something
  asks for it. What it needs of the type arguments, and whether a part of the type lacks
  the trait, is worked out at the end of the module together with the needs of
  hand-written impls.
- The body of a derived impl is made when evidence in the typed program refers to it, in
  the module of the type. It is an ordinary `core.Impl`: the order of constants, the
  rule about actors, dictionaries, loops, the verifiers and both backends treat it like one
  that was written. What nothing uses costs nothing, and is not in the output.
- Tuples belong to no module. Their impls are in the Prelude, one for each size that is used.
- `Type:member` is a direct reference to the method of the impl.
- *(step 4b)* `T:decoder` for a recursive `T` refers to itself inside the `Decoder`
  wrapper's lambda, so evaluation is delayed behind a function.
- Values do not say which type they have at run time: records carry no `$type` in JavaScript.

## 7. Implementation phases

1. Nested constraint propagation, `Type:member` grammar: done before the revival.
2. Show, Eq and Ord, operators, interpolation, `print` and `println`: step 4a.
3. `Encode` and `Decode`: traits, impls for the built-in types, `Instant` and `Duration`,
   deriving, the visibility of `Decode` for opaque types: step 4b.
4. Adoption: rex-website's kanban (`Pages/Kanban.rex` has hand-rolled decoding) and
   diamond-viewer's stubbed JSON parsing: step 4b.

## 8. Testing

- Show, Eq and Ord: random types and values of which the test knows how they compare and what
  they look like, in compiled programs on both targets.
- Cases for each rule of §4.6 to §4.9, errors included.
- *(step 4b)* Round-trip property per shape: enums, positional payloads, records, nested
  records, recursive ADTs, parametric containers, Maybe-field
  presence/absence/null, Map with non-String keys.
- *(step 4b)* Golden wire-format files shared by Go and JS backend tests.
- *(step 4b)* Errors: function field, opaque decode outside module, unknown `$tag`,
  missing field path in `DecodeError`, fractional-to-Int, bare `decoder` call.

## 9. Deviations from the April 2026 memo

| Memo | This spec | Why |
|---|---|---|
| `Type.encode` member syntax | bare trait fns + `Type:member` | `.` collides with module access; types decide about the rest |
| records encode with `$tag` | bare objects | decoder knows the type statically; clean interop; `$tag` only where genuinely needed (ADT variants) |
| "values always an object" | scalars encode as JSON scalars | round-trip is type-directed; wrapping adds noise without information |
| encode returns `String` | `encode : a -> Json`, `encodeString` for text | composes with `Std:Json` values and future pretty-printing |
| no stance on Maybe fields | omitted-key rule (§5) | this *is* the backward-compat story the memo wanted |
