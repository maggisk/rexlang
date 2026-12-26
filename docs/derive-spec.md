# Auto-Derive Spec — Show, Eq, Ord, Encode, Decode

Status: **accepted**. Show, Eq and Ord are step 4a of `revival-plan.md`, Encode and
Decode step 4b.

## 1. Summary

The compiler derives impls of five traits for every type that can have them, with no
opt-in and no `deriving` keyword:

| Trait | Method | Derived for |
|---|---|---|
| `Show` | `show : a -> String` | every type that is declared, and tuples |
| `Eq` | `eq : a -> a -> Bool` | the same, unless a value can contain a function or something from the host language |
| `Ord` | `compare : a -> a -> Ordering` | as `Eq`, but not for a type with a written impl of `Eq`, see §4.8 |
| `Encode` | `encode : a -> Json` | as `Eq` |
| `Decode` | `decoder : Decoder a` | as `Eq`, see also §4.7 |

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
- No hand-written `repoToJson`, and no decoders that match on `JObj` in application
  code. For every type `T` that can be encoded and decoded and value `x : T`,
  `T:decode (encodeString x) == Ok x`, but for the values listed in §5. The JSON is the same
  on both targets.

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

`Show`, `Eq` and `Ord` are in the Prelude. In `Std:Json`:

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

Written by hand are only the impls for numbers, `String`, `Bool`, `()`, lists and `Map`, which
are about what is in a map and not about its tree, those of Encode and Decode for `Json`, and
those of Show, Encode and Decode for `Instant` and `Duration`. All others are derived, also those
for tuples of any size, `Ordering`, `Maybe`, `Result` and `Weekday`.

### 4.2 Trait methods

`show x`, `eq x y`, `compare x y` and `encode x` work on every type that has an impl,
derived or not. A function that calls them for a type that its callers choose has a
constraint: `describe : Show a => a -> String`.

`decoder` takes no argument, so its type follows from what is expected of it: a signature, or
how the result is used.

```rex
load : String -> Result Card DecodeError
load body = decodeString decoder body
```

If nothing decides it, that is an error, which suggests a signature or `Card:decoder`. There is
no bare function `decode`: in `Std:Json.Decode` that name starts a pipeline of decoders.

### 4.3 `Type:member` — static member access

An expression: `PascalCaseIdent ':' lowercaseIdent`, written without whitespace.

```rex
Card:show card                   -- Card -> String
Card:encode card                 -- Card -> Json
Card:decode body                 -- String -> Result Card DecodeError
Card:decoder                     -- Decoder Card
```

Resolution: `T:m` resolves to the impl of method `m` for type `T` — derived or
hand-written — selected **at compile time**. `T` must be a type name in scope.
If two traits in scope both define a method `m` with an impl for `T`, it is a
compile error naming both traits (expected to be rare; no disambiguation
syntax in v1). A hand-written impl comes before a derived one, so a trait of one's own can
have a method called `show` too.

Special member: `T:decode` means `Std:Json.Decode.decodeString T:decoder`, with type
`String -> Result T DecodeError`. If the module knows a trait of somebody else that has a method
called `decode` and an impl for `T`, that one is meant.

A module that writes `T:decode` or `T:decoder` does not have to import `Std:Json.Decode`. It is
loaded as if it were imported without names, so `Decoder` and `DecodeError` need an import only
where they are mentioned.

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

### 4.4 Types of the decoders

For a type `T` without parameters:

```rex
T:decoder : Decoder T
T:decode  : String -> Result T DecodeError
```

`Decoder` and `DecodeError` are the types of `Std:Json.Decode`, so everything there works with
derived decoders too: `field "cards" (list Card:decoder)`.

### 4.5 Types with parameters

Nobody passes the coders of elements by hand. They follow from the types, like the impls of
every other trait:

```rex
Maybe:encode  : Encode a => Maybe a -> Json
Maybe:decoder : Decode a => Decoder (Maybe a)
List:decoder  : Decode a => Decoder [a]
Map:decoder   : (Decode k, Ord k, Decode v) => Decoder (Map k v)

-- a list of cards from a string:
load : String -> Result [Card] DecodeError
load body = decodeString List:decoder body      -- or: decodeString decoder body
```

If nothing decides the type of the elements, `List:decoder` is an error like a bare `decoder`.
Tuples have no name to write before the `:`, so there it is `decoder`.

### 4.6 Overriding

A hand-written impl takes the place of the derived one:

```rex
impl Show Card where
    show c = "#" ++ show c.id

impl Encode Card where
    encode c = JObj [("id", JNum (toFloat c.id))]
```

`Card:show`, `"${card}"` and the derived impls of types that contain a `Card` then use it.

An impl of one of these traits for a type can only be in the module of the type. Anywhere
else it is an error that says where to write it: the code in that module could already use
the derived one, and then one program would show a type in two ways. An impl of one of them
for a built-in type or a tuple is an error for the same reason.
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
- **`Decode`**: the derived impl is usable only **within the defining module**, directly
  or as a part of another type. What counts is the module of the use that chooses the
  impl, also if that only passes it on, to a function with `Decode a =>`. In any other module
  a type that contains `T` has no derived decoder either, wherever it is declared, and
  `T:decoder` is an error:

  ```
  Email is opaque — its derived decoder would bypass the module's smart
  constructors. Define `impl Decode Email` in module Email to allow decoding.
  ```

  If the module belongs to another package, the advice is to decode something else.

  The same goes for a derived impl of any trait that gets there through impls that somebody
  wrote: if `impl Show (Parsed a)` needs `Decode a`, then a type with a `Parsed Email` in it
  cannot be shown either.

  A hand-written `impl Decode T` in the defining module propagates to
  importers like any impl (the author opted in and can validate inside the
  decoder).

Rationale: decoding *constructs* values, so an exported derived decoder would
break every invariant smart constructors protect. Encode/show only read.

### 4.8 Which types have an impl

| A value contains | Show | Eq, Ord | Encode, Decode |
|---|---|---|---|
| only data (incl. recursive) | ✓ | ✓ | ✓ |
| a function | ✓ (`<function>`) | ✗ | ✗ |
| something of an external type (`Pid`, `JsRef`, `Conn`, own ones) | ✓ (`<Pid>`: the name of the type) | ✗ | ✗ |

What counts is the impls, so a type that contains another one with a hand-written impl is
fine, whatever that contains.

**A written `Eq`.** A type with an impl of `Eq` in the source has no derived `Ord`, because that could put one
of two values before the other that are equal. If it should have one, somebody has to write it. Until
then a type that contains it has no derived `Ord` either:

```
T has no Ord, because it has an impl of Eq of its own, which a derived order could
contradict. Write an impl of Ord for T, or compare something else
```

The other way round, a type with a written `Ord` still has a derived `Eq`.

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
despite being opaque.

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

## 5. Wire format

Settled here and frozen: `encodeString` gives the same text for the same value on both targets,
byte for byte.

| Rex value | JSON |
|---|---|
| `Int`, `Float` | number. Whole ones without a decimal point: `2`, also for the Float 2.0 |
| `String` | string |
| `Bool` | `true`, `false` |
| `()` | `null` |
| `[a]` | array |
| tuple | array with one element for each part: `[1, "x"]` |
| record | object, fields in the order of the declaration: `{"id": 1, "title": "x"}` |
| a type of which no constructor has arguments | string: `"Todo"` |
| any other type | object with the constructor in `$tag` and the arguments by position: `{"$tag": "Rgb", "0": 1, "1": 2, "2": 3}`, `{"$tag": "Nothing"}` |
| `Map k v` | array of pairs, sorted by key: `[["a", 1], ["b", 2]]` |
| `Set a` | array, sorted: `["a", "b"]` |
| `Json` | itself. An object that has a key twice is no JSON that `parse` would give back: there the last value counts |
| `Instant`, `Duration` | number: milliseconds |

### Writing

- **`$tag`** cannot be the name of a field, because those start with a lowercase letter.
- **Records carry no `$tag`.** The decoder knows the type, and other programs get plain objects.
- **Fields that are a Maybe** are written the way it is usual in JSON: nothing at all for
  `Nothing`, and `"key": <x>` for `Just x`.
  - What counts is the declared type of the field, with aliases replaced, and only the Maybe of
    `Std:Maybe`. The field of `type Box a = { v : a }` is no Maybe, also not in a
    `Box (Maybe Int)`: `{"v": {"$tag": "Just", "0": 1}}`.
  - Only one Maybe is left out. In a field of type `Maybe (Maybe a)` the inner one has its
    `$tag`, so that `Just Nothing` and `Nothing` differ.
  - Everywhere else (in lists, tuples, constructors or alone), a Maybe is a type like others:
    `{"$tag": "Just", "0": 1}`.

### Reading

- **Constructors without arguments** are read in both forms, `"Todo"` and
  `{"$tag": "Todo"}`, whatever the others of the type are. So stored JSON can still be read after
  a constructor of the type got its first argument, or the last one lost it.
- **Fields**: unknown ones are ignored, and their order does not matter. One that is missing is an
  error, unless it is a Maybe: then it is `Nothing`. So a type can get another Maybe field, and
  stored JSON can still be read.
- **A Maybe field with `null`** is `Nothing` too, because other programs write that. The
  exception is a value that is `null` itself, such as `()` and `JNull`: in a field of type
  `Maybe Json`, `null` is `Just JNull`. In general, `null` is `Nothing` if the decoder of the value
  refuses it.
- **An array for a tuple** has to have the right length.
- **An array for a Map** can have any order. Of several pairs with the same key the last one counts.
- **Errors** say where: `path` has the keys and indices that lead to the wrong or missing part, such
  as `["cards", "[2]", "column"]`. An unknown constructor is an error that lists those that there are.

### What does not come back

`T:decode (encodeString x)` is `Ok x`, but for this:

- An `Int` beyond ±(2^53 - 1) (9,007,199,254,740,991) can be rounded when it is written, because the
  numbers of `Json` are Floats. The decoder of `Int` refuses numbers beyond that, and those with a
  fraction. It refuses 2^53 itself too, because the text 9007199254740993 becomes the same Float.
- A `Float` that is NaN or infinite is written as `null`. The decoder of `Float` refuses that, and in
  a Maybe field it comes back as `Nothing`.
- A value that becomes more than 500 lists and objects inside each other is written, but
  `parse` refuses it with an `Err`. That protects every decoder from documents that somebody else
  wrote. The way out is a list, which is one level however long it is: `[Step]` in place of
  `type Steps = Done | Next Step Steps`.
- A `Json` value with an object that has a key twice. It is written with both, and `parse` keeps
  the last value at the place of the first.

`encode` of a recursive value uses stack for each level, like `show` and `==`. 500 levels are no
problem on either target, and neither are they for a derived decoder. The exception is JavaScript
with a recursive type that has very many fields, more than about 600: there each level takes so much
stack that fewer than 500 fit, and going beyond them ends the program with an error.

The order in which a derived `encode` calls the `encode` of the fields is not promised. It only
shows if one that somebody wrote does something else too, such as asking an actor.

## 6. In the compiler

- The types of a program only depend on which impls there are, and every type has
  one or cannot have one. So the checker finds the derived impl of a type when something
  asks for it. What it needs of the type arguments, and whether a part of the type lacks
  the trait, is worked out at the end of the module together with the needs of
  hand-written impls.
- The body of a derived impl is made when evidence in the typed program refers to it, in
  the module of the type or that of the trait, whichever is checked later. So everything that
  the impl refers to comes before it, and it does not matter who asks first. It is an ordinary `core.Impl`: the order of constants, the
  rule about actors, dictionaries, loops, the verifiers and both backends treat it like one
  that was written. What nothing uses costs nothing, and is not in the output.
- Tuples belong to no module. Their impls are in the module of the trait, one for each size
  that is used.
- `Type:member` is a direct reference to the method of the impl.
- A derived `decoder` refers to other decoders only inside of the function in the `Decoder`,
  so making one does nothing, also for a recursive type. The decoder for the elements of a
  list is made once for each list.
- Whether a `Decode` goes through a derived decoder of an opaque type is looked at where a module
  chooses an impl, because it depends on the module that asks.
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
- Encode and Decode: the same with the JSON that the test expects. What is decoded is what was
  encoded, also with unknown fields and another order of fields, and a missing or wrong part gives an
  error with its path.
- One file of expected JSON for both targets, with every row of the table in §5.
- Errors: function field, opaque type outside of its module, unknown `$tag`, missing field,
  fraction for an Int, `decoder` of which nothing decides the type.

## 9. Deviations from the April 2026 memo

| Memo | This spec | Why |
|---|---|---|
| `Type.encode` member syntax | bare trait fns + `Type:member` | `.` collides with module access; types decide about the rest |
| records encode with `$tag` | bare objects | decoder knows the type statically; clean interop; `$tag` only where genuinely needed (ADT variants) |
| "values always an object" | scalars encode as JSON scalars | round-trip is type-directed; wrapping adds noise without information |
| encode returns `String` | `encode : a -> Json`, `encodeString` for text | composes with `Std:Json` values and future pretty-printing |
| no stance on Maybe fields | omitted-key rule (§5) | this *is* the backward-compat story the memo wanted |
