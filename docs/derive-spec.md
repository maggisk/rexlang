# Auto-Derive Spec — Show / Eq / Encode / Decode

Status: **accepted — phases 1–2 implemented** (nested constraint propagation;
`Type:member` grammar, static resolution, return-position rule, Go/JS codegen)
Supersedes the April 2026 design memo (deviations listed in §12).

## 1. Summary

The compiler derives four capabilities for every eligible type, with no opt-in
and no `deriving` keyword:

| Capability | Access | Dispatch |
|---|---|---|
| `show`   | bare trait function (exists today) | runtime, on the argument |
| `eq`     | bare trait function (exists today) | runtime, on the argument |
| `encode` | bare trait function (new `Encode` trait) | runtime, on the argument |
| `decode` | `Type:decode` / `Type:decoder` only | **static** — resolved at compile time |

The split is forced by how Rex traits dispatch: impls are selected at runtime
from the value's tag (`RuntimeTypeName`). `show`/`eq`/`encode` always have an
argument value to inspect; `decode` is selected by its *return* type, for which
no value exists. Deriving `decode` therefore uses a new statically-resolved
syntax, `Type:member`, instead of trait dispatch — no return-type inference, no
ambiguity errors, no dictionary passing.

Users never write impls to get this. Hand-written `impl` blocks override the
derived behavior using existing syntax (§4.6).

## 2. Goals and non-goals

Goals:

- Kill JSON boilerplate: no hand-written `repoToJson`, no hand-rolled
  `JObj`-matching decoders in application code.
- `"${anyValue}"` works — string interpolation's `Show` dispatch covers all
  user types.
- Round-trip guarantee: for every eligible type `T` and value `x : T`,
  `Type:decode (encodeString x) == Ok x`.
- Identical wire format across Go and JS backends.

Non-goals:

- User-defined derivation or metaprogramming. The derived set is fixed at four.
- Return-type-directed inference for bare `decode` (see §13 for a possible
  future sugar; it is explicitly out of scope for v1).
- Schema evolution/migration tooling beyond the lenient decode rules in §5.

## 3. Prerequisite

**Nested constraint propagation** (already `[NOW]` on the roadmap): `impl Eq
(List a)` must require `Eq a`, etc. Derived impls for parametric types lean on
this — deriving `Encode` for `type Foo = { cards : List Card }` is exactly an
"instance for `List a` requires instance for `a`" dependency. Implement this
first.

## 4. Surface design

### 4.1 New traits

In `Std:Json`:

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

`Show` and `Eq` stay in the Prelude as today. The compiler derives impls of all
four traits for every eligible type (§4.8). Existing hand-written stdlib impls
(`Show (List a)`, `Eq (Maybe a)`, …) are kept; derivation skips any
(trait, type) pair that already has an impl.

### 4.2 Bare trait functions

`show x`, `eq x y`, `encode x` work on every eligible type via the existing
runtime dispatch — derived impls register in `__instances__` exactly like
hand-written ones.

Bare `decoder` is a compile error. General rule: **a trait method whose type
mentions the trait variable only in return position cannot be called
unqualified** (there is no argument to dispatch on). The error message must
point at the fix:

```
cannot infer which impl of `decoder` to use — the type appears only in
the return position. Use the qualified form: Card:decoder
```

### 4.3 `Type:member` — static member access

New expression form: `PascalCaseIdent ':' lowercaseIdent`, written without
whitespace.

```rex
Card:decode body                 -- String -> Result Card DecodeError
Card:decoder                     -- Decoder Card
Card:encode card                 -- Card -> Json  (static, no dispatch)
Card:show card                   -- Card -> String
```

Resolution: `T:m` resolves to the impl of method `m` for type `T` — derived or
hand-written — selected **at compile time**. `T` must be a type name in scope.
If two traits in scope both define a method `m` with an impl for `T`, it is a
compile error naming both traits (expected to be rare; no disambiguation
syntax in v1).

Special member: `T:decode` is generated sugar for
`Std:Json.Decode.decodeString T:decoder`, with type
`String -> Result T DecodeError`.

`T:m` is a first-class value — it can be passed to higher-order functions
(`Http.expectJson Card:decoder GotCard`).

Grammar disambiguation (all existing uses of `:` survive unchanged):

| Form | Shape | Meaning |
|---|---|---|
| `lower:Pascal` | import position | package:Module (`tearex:Html`) |
| `Pascal:Pascal` | import position | namespace:Module (`Std:List`) |
| `Pascal:lower` | expression position | **type member (new)** |
| `lower : Type` | declaration, spaced | type annotation |

Annotation heads are lowercase and `:` is spaced (enforced at parse time), so
there is no ambiguity even before considering whitespace. Lexer/parser: in
`parseAtom`, an uppercase ident immediately followed (no whitespace, same
line) by `:` and a lowercase ident produces `ast.TypeMember{TypeName, Member,
Line}`.

`Module.member` (uppercase `.`, existing `DotAccess`) is unaffected. A module
`Card` and a type `Card` coexist: `Card.helper` is the module function,
`Card:decode` is the type member.

### 4.4 Generated decode signatures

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

### 4.5 Parametric types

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

The bare trait functions on parametric types keep working via the existing
runtime element dispatch (`show (Just 1)` works today and continues to).

Tuples are supported *inside* derived structures (the generator emits internal
anonymous coders) but have no standalone `Type:` form in v1 — use
`Json.Decode` combinators for a top-level tuple.

### 4.6 Overriding

A hand-written impl suppresses derivation for that (trait, type) pair, using
syntax that exists today:

```rex
impl Encode Card where
    encode c = JObj [("id", JNum (toFloat c.id))]   -- custom shape

impl Decode Card where
    decoder = field "id" int |> map mkCard          -- custom + validating
```

`Card:encode` / `Card:decoder` then resolve to the hand-written impl — the
`Type:` form is "the impl for this type", not "the derived code".

### 4.7 Opaque types

For `export opaque type T = ...`:

- **`Show` / `Eq` / `Encode`**: derived and usable everywhere, including by
  importers. Yes, `show`/`encode` reveal the internal representation — same
  tradeoff as structural `==` today and Elm's `Debug.toString`. A module that
  must hide internals writes an override impl (§4.6).
- **`Decode`**: the derived impl is usable only **within the defining module**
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

### 4.8 Eligibility

| Type contains | Show | Eq | Encode | Decode |
|---|---|---|---|---|
| only data (incl. recursive) | ✓ | ✓ | ✓ | ✓ |
| a function type | ✓ (renders `<function>`) | ✗ | ✗ | ✗ |
| `Pid a` | ✓ (renders `<pid>`) | ✗ | ✗ | ✗ |
| `JsRef`, `Conn`, `Listener` (host handles) | ✓ (renders `<jsref>` etc.) | ✗ | ✗ | ✗ |
| an opaque type (outside its module) | ✓ | ✓ | ✓ | ✗ (§4.7) |

"✗" means no impl is derived; using the capability is a compile error that
names the offending field and reason:

```
no Encode impl for Config: field `onClick` has a function type, which
cannot be serialized
```

Ineligibility is viral: a type containing an ineligible type is itself
ineligible for that capability.

`Std:DateTime` ships hand-written impls for `Instant` and `Duration`
(milliseconds as a JSON number) so timestamps in records are serializable
despite being opaque.

## 5. Wire format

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

## 6. Typechecking and elaboration

- **Derivation point**: after parse, before typecheck, the compiler
  synthesizes impl ASTs for every `TypeDecl` in each module (skipping pairs
  with hand-written impls and ineligible capabilities). Synthesized impls flow
  through the existing machinery: `__instances__`, `__ctor_types__`,
  cross-module propagation, constraint tracking. Whole-program compilation
  plus `ir/shake.go` tree-shaking keeps unused derived code out of output.
- **`Type:member` elaboration**: resolved during typecheck to a direct
  reference to the impl's method function (the same target static trait
  dispatch already uses in codegen). No runtime registry lookup.
- **Return-position rule** (§4.2): reject unqualified calls of trait methods
  whose scheme mentions the trait variable only in the return type.
- **Defaulting guard**: the free-TVar-defaults-to-`Int` rule must never apply
  to a type variable carrying a trait constraint. (Should be unreachable for
  `Decode` given the static form, but assert it — a derived parametric impl
  still introduces constrained vars.)
- **Recursive types**: `T:decoder` for a recursive `T` self-references inside
  the `Decoder` wrapper's lambda — generate with `let rec`; no laziness issue
  since `Decoder` delays evaluation behind a function.

## 7. Codegen notes

- Derived impls compile exactly like user impls; no new codegen paths for Go.
- **JS backend gap — records have no runtime tag.** Records compile to plain
  JS objects, so runtime trait dispatch (bare `show x` where `x` is
  polymorphic and flows a record) cannot identify the impl. Fix: emit
  `$type: "Card"` on JS record creation. Required follow-ups:
  - record update (spread) preserves `$type` automatically;
  - structural `==` / derived `eq` in JS must skip the `$type` key;
  - `encode` must not emit `$type`;
  - record *pattern matching* must not be affected (it matches on fields).
  Write the failing test first: `xs |> map show` over a `List Card` compiled
  with `--target=browser`.
- Go structural equality on records is a type switch — unaffected.

## 8. Implementation phases

1. **Prereq**: nested constraint propagation (`Eq (List a)` requires `Eq a`).
2. **Grammar**: `TypeMember` lexing/parsing + return-position rejection rule.
   Tests: parse, annotation non-ambiguity, module-vs-type coexistence.
3. **Stdlib**: `Encode` trait + `encodeString` in `Std:Json`; `Decode` trait
   in `Std:Json.Decode`; primitive member aliases; DateTime impls.
4. **Derivation engine**: synthesize Show/Eq/Encode impls; eligibility checks
   and error messages; wire format per §5 including Maybe-field rules.
5. **Decode generation**: `T:decoder` (and parametric forms), `T:decode`
   sugar, opaque-type visibility rule.
6. **JS backend**: `$type` on records + the §7 follow-ups; cross-backend
   golden tests (identical `encodeString` output).
7. **Adoption**: migrate rex-website kanban (`Pages/Kanban.rex` hand-rolled
   decoding) and diamond-viewer's stubbed JSON parsing; new
   `examples/derive.rex`; README + CLAUDE.md sections.

## 9. Testing

- Round-trip property per shape: enums, positional payloads, records, nested
  records, recursive ADTs, parametric containers, Maybe-field
  presence/absence/null, Map with non-String keys.
- Golden wire-format files shared by Go and JS backend tests.
- Error cases: function field, opaque decode outside module, unknown `$tag`,
  missing field path in `DecodeError`, fractional-to-Int, bare `decoder` call.
- Override precedence: hand-written impl beats derived; `T:member` resolves to
  the override.
- Interpolation: `"${card}"` uses derived Show.

## 10. Deviations from the April 2026 memo

| Memo | This spec | Why |
|---|---|---|
| `Type.encode` member syntax | bare trait fns + `Type:member` | `.` collides with module access; runtime dispatch already solves three of four cases |
| records encode with `$tag` | bare objects | decoder knows the type statically; clean interop; `$tag` only where genuinely needed (ADT variants) |
| "values always an object" | scalars encode as JSON scalars | round-trip is type-directed; wrapping adds noise without information |
| encode returns `String` | `encode : a -> Json`, `encodeString` for text | composes with `Std:Json` values and future pretty-printing |
| no stance on Maybe fields | omitted-key rule (§5) | this *is* the backward-compat story the memo wanted |

## 11. Future (non-normative)

Bare `decode body` as sugar: elaborate to `T:decode` when inference pins the
call site to a concrete `T`; error otherwise. Strictly additive on top of this
spec. Blocked on having expression/let-level type annotations, which Rex
currently lacks — without them the "ambiguous, add an annotation" error has no
good fix. Revisit after v1 ships.
