-- Http.Server — HTTP server built on Go's net/http
--
-- One Go builtin (httpServe) handles listening and HTTP parsing.
-- Everything else is pure Rex.

import Std:List (filter, map)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result)
import Std:String (split, toLower)


-- # Types


export type Request =
    { method  : String
    , path    : String
    , headers : [(String, String)]
    , body    : String
    , query   : [(String, String)]
    }

export type Response =
    { status  : Int
    , headers : [(String, String)]
    , body    : String
    }


-- # Server


-- | Answer requests on a port, with a function that makes a response of each. It only returns if that cannot start.
--
-- A body of more than 10 MB gives the status 413, and the function does not hear of it. A response to GET with the status 200 gets an ETag,
-- unless it has one, and only the status 304 is sent if the browser already has the body.
export external httpServe : Int -> (Request -> Response) -> Result () String

export
serve : Int -> (Request -> Response) -> Result () String
serve = httpServe


-- # Response helpers


export
ok : String -> Response
ok body =
    Response { status = 200, headers = [("Content-Type", "text/plain; charset=utf-8")], body = body }

test "ok response" =
    assert ((ok "hello").status == 200)


export
html : Int -> String -> Response
html code body =
    Response { status = code, headers = [("Content-Type", "text/html; charset=utf-8")], body = body }

test "html response" =
    assert ((html 200 "<h1>hi</h1>").status == 200)


export
json : Int -> String -> Response
json code body =
    Response { status = code, headers = [("Content-Type", "application/json")], body = body }

test "json response" =
    assert ((json 201 "{}").status == 201)


export
text : Int -> String -> Response
text code body =
    Response { status = code, headers = [("Content-Type", "text/plain; charset=utf-8")], body = body }

test "text response" =
    assert ((text 404 "not found").status == 404)


export
redirect : Int -> String -> Response
redirect code url =
    Response { status = code, headers = [("Location", url)], body = "" }

test "redirect" =
    assert ((redirect 302 "/login").status == 302)


-- | Set a header of a response. It replaces one of the same name, but there can be several with the name Set-Cookie.
export
withHeader : String -> String -> Response -> Response
withHeader name value resp =
    let
        isOther (other, _) =
            toLower other != toLower name || toLower name == "set-cookie"
    in { resp | headers = (name, value) :: filter isOther resp.headers }

test "withHeader" =
    let response = html 200 "hello" |> withHeader "X-Custom" "value" |> withHeader "content-type" "text/css"
    assert (response.headers == [("content-type", "text/css"), ("X-Custom", "value")])

test "withHeader with cookies" =
    let response = redirect 302 "/" |> withHeader "Set-Cookie" "a=1" |> withHeader "Set-Cookie" "b=2"
    assert (response.headers == [("Set-Cookie", "b=2"), ("Set-Cookie", "a=1"), ("Location", "/")])


-- # Request helpers


findPair : String -> [(String, String)] -> Maybe String
findPair key pairs =
    match pairs
        when [] ->
            Nothing
        when [(k, v) | rest] ->
            if k == key then
                Just v
            else
                findPair key rest


-- | The value of a header, or of the first one with this name. Upper and lower case make no difference.
export
getHeader : String -> Request -> Maybe String
getHeader name req =
    req.headers
    |> map (\(other, value) -> (toLower other, value))
    |> findPair (toLower name)

test "getHeader found" =
    let req = Request { method = "GET", path = "/", headers = [("Host", "example.com")], body = "", query = [] }
    assert (getHeader "Host" req == Just "example.com")
    assert (getHeader "host" req == Just "example.com")

test "getHeader not found" =
    let req = Request { method = "GET", path = "/", headers = [], body = "", query = [] }
    in assert (getHeader "Host" req == Nothing)


export
getQuery : String -> Request -> Maybe String
getQuery name (Request { query = qs }) =
    findPair name qs

test "getQuery found" =
    let req = Request { method = "GET", path = "/", headers = [], body = "", query = [("page", "2")] }
    in assert (getQuery "page" req == Just "2")

test "getQuery not found" =
    let req = Request { method = "GET", path = "/", headers = [], body = "", query = [] }
    in assert (getQuery "page" req == Nothing)


-- # Path helpers


export
segments : String -> [String]
segments path =
    path |> split "/" |> filter (\s -> s != "")

test "segments" =
    assert (segments "/users/42/posts" == ["users", "42", "posts"])

test "segments root" =
    assert (segments "/" == [])

test "segments no leading slash" =
    assert (segments "users" == ["users"])
