# Examples

Run the tests of one with `rex test examples/list.rex`. Those that print something also run as programs: `rex examples/io.rex`.

| File | Description |
| --- | --- |
| `factorial.rex` | Recursive factorial |
| `fibonacci.rex` | Recursive Fibonacci |
| `adt.rex` | Algebraic data types |
| `pattern_match.rex` | Pattern matching on multiple types |
| `negative_patterns.rex` | Negative numbers in patterns |
| `higher_order.rex` | Higher-order functions |
| `pipe.rex` | Pipe operator `\|>` |
| `list.rex` | List stdlib |
| `tuple.rex` | Tuples and destructuring |
| `param_patterns.rex` | Patterns as parameters |
| `mutual_recursion.rex` | Mutual recursion (auto-detected) |
| `derive.rex` | Showing, comparing and ordering types, and their JSON, without writing impls |
| `traits.rex` | Traits, parameterized instances, and compile-time constraint tracking |
| `map.rex` | `Std:Map` sorted map |
| `set.rex` | `Std:Set`, for values without duplicates |
| `interpolation.rex` | String interpolation with `${expr}` |
| `import.rex` | Module imports (selective and qualified) |
| `maybe.rex` | `Maybe` type from `Std:Maybe` |
| `io.rex` | Printing with `Std:IO` |
| `string.rex` | String stdlib |
| `math.rex` | Math stdlib |
| `floats.rex` | Float arithmetic |
| `modulo.rex` | Modulo operator |
| `short_circuit.rex` | `&&` and `\|\|` only evaluate their right side when it matters |
| `annotations.rex` | Optional type annotations |
| `type_alias.rex` | Type aliases: simple, parametric, function types |
| `records.rex` | Records: creation, access, update, nested dot-paths |
| `fields_after_parens.rex` | Fields of what a function gives: `(owner task).name` |
| `actors.rex` | Actor-model concurrency with `Std:Process`: a counter, and an actor that fails |
| `chat_actors.rex` | A chat room with actors |
| `parallel.rex` | Parallel map with `Std:Parallel` |
| `stream.rex` | Lazy streams with `Std:Stream` |
| `multiline.rex` | Multi-line strings with `"""` |
| `tagged_template_html.rex` | A tagged template that escapes HTML |
| `number_literals.rex` | Hex, octal, binary literals, underscores and exponents |
| `let_block.rex` | Let-blocks with multiple bindings |
| `let_records.rex` | Taking records apart in a `let` |
| `local_signatures.rex` | Type annotations for definitions in a `let` |
| `let_lines.rex` | Lines of a `let` that only do something, and `<-` for `Result` and `Maybe` |
| `forward_ref.rex` | Forward references between top-level bindings |
| `testing.rex` | Built-in test framework |
| `json_decode.rex` | JSON decoder combinators with `Std:Json.Decode` |
| `json_api.rex` | Typed records from JSON strings |
| `http.rex` | HTTP server with `Std:Http.Server` |
| `http_client.rex` | Asking an HTTP server with `Std:Http.Client`, and reading its JSON |
| `tcp_echo.rex` | TCP echo server with `Std:Net` and `Std:Process` |
| `user_modules/` | User module imports with `src/` directory, and a module with files for each target (`platform`) |
