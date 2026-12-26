# An HTTP client: `Std:Http.Client`

Status: **accepted** by the owner on 2026-12-26, and built. `conformance/http_client_test.go` asks a server on both targets.

## 1. Why

A Rex program can be a server (`Std:Http.Server`), but it cannot ask one. tea-rex has a client of its own, which only works in the browser and only as a command of a page. A command-line tool that
reads an API, or a server that calls another one, needs a companion file today.

Goals: one module for both targets, JSON of any type without extra code, and errors that say what went wrong.

Not goals: files and other binary data (a `String` is text), streaming, WebSockets, cookies that are kept between requests.

## 2. What it looks like

```rex
import Std:Http.Client (HttpError, errorText, getJson)
import Std:IO (println)
import Std:Result (Result, Ok, Err)

type Repo = { full_name : String, stargazers_count : Int }

stars : String -> Result Int HttpError
stars name =
    let repo <- getJson "https://api.github.com/repos/${name}"
    in Ok repo.stargazers_count

main _ =
    match stars "golang/go"
        when Ok n ->
            let println "${n} stars"
            in 0
        when Err e ->
            let println (errorText e)
            in 1
```

`fetch` waits for the answer and returns it, like `readFile`. There is no callback and no `async`. Several requests at once are `pmap getJson urls`.

Everything that is not a simple GET or POST is put together with `|>`:

```rex
save : String -> Card -> Result Card HttpError
save token card =
    let response <- request "PUT" "https://example.com/cards/1"
            |> withHeader "Authorization" "Bearer ${token}"
            |> withJson card
            |> withTimeout 5000
            |> fetch
    in readJson response
```

## 3. What is in the module

```rex
export type Request =
    { method : String, url : String, headers : [(String, String)], body : String, timeout : Int }

export type Response =
    { status : Int, headers : [(String, String)], body : String }

export type HttpError
    = NoAnswer String      -- no connection, no such server, a URL that is none
    | TimedOut
    | BadStatus Response   -- not from 200 to 299
    | BadBody String       -- not the JSON that the program expects
```

| | |
| --- | --- |
| `request : String -> String -> Request` | method and URL |
| `withHeader : String -> String -> Request -> Request` | replaces one with the same name |
| `withBody : String -> Request -> Request` | text |
| `withJson : Encode a => a -> Request -> Request` | the body and its `Content-Type` |
| `withTimeout : Int -> Request -> Request` | in milliseconds |
| `fetch : Request -> Result Response HttpError` | **any status is `Ok`** |
| `readJson : Decode a => Response -> Result a HttpError` | `BadStatus` unless it is 200 to 299 |
| `getJson : Decode a => String -> Result a HttpError` | `fetch`, then `readJson` |
| `postJson : (Encode a, Decode b) => String -> a -> Result b HttpError` | the same with a body |
| `getHeader : String -> Response -> Maybe String` | upper and lower case make no difference |
| `errorText : HttpError -> String` | for people |

## 4. The same on both targets

- **A timeout for the whole request, 30 seconds** unless the program says something else. Without one, a server that never answers would stop the program for good.
- Up to 20 redirects are followed.
- Names of headers in a `Response` are in lower case. Several with one name are one, with `, ` between the values, but for `set-cookie`.
- What is not ASCII in a header is UTF-8. A body is read as UTF-8, whatever its `Content-Type` says.
- A URL with a name and a password in it is a `NoAnswer`. They belong into the header `Authorization`.
- A GET or HEAD with a body is a `NoAnswer`, because a browser refuses it.
- An empty answer is `()` for `readJson` where the program expects that, so that a 204 is no error.
- The text in `NoAnswer` comes from Go or the browser and differs. Programs should not compare it.

## 5. What a browser does not allow

- **A page can only read answers of its own server**, and of others that permit it (CORS). Everything else is a `NoAnswer`, and the browser does not say why.
- A URL without a server, such as `/api/cards`, means the server of the page. Natively it is a `NoAnswer`.
- Some headers cannot be set (`Host`, `Cookie`) or read (`Set-Cookie`).
- **The handler of an event cannot wait** (`docs/actors-spec.md`). A `fetch` directly in one fails with the message that `call` has today. It starts an actor for the request, and tea-rex does
  that for its commands.

## 6. How it is built

Natively, an external in Go that blocks, as `readFile` does. In the browser, `fetch` of JavaScript, whose answer goes to an actor that `fetch` of Rex waits for.

`Std:Http.Server` has a `Request` and a `Response` too, and they stay separate types: a request that comes in has a path and a query, one that goes out a URL and a timeout. A module that uses both
imports one of them with a name, `import Std:Http.Client as Client`.

## 7. Later

tea-rex can use this module for its own `Http`. Then its requests also work on the server, where they are errors today. That is a change there, and not part of this.
