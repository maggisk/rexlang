-- Http.Client — asks HTTP servers, natively and in a browser. docs/http-client-spec.md has the rules.
--
--     stars : String -> Result Int HttpError
--     stars name =
--         let repo <- getJson "https://api.github.com/repos/${name}"
--         in Ok repo.stargazers_count

import Std:Json (Encode, encodeString)
import Std:Json.Decode (Decode, decodeString, decoder, errorToString)
import Std:List (filter)
import Std:Math (min)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)
import Std:String (length, substring, toLower, toUpper, trim)


-- # Types


-- | What to ask. The timeout is in milliseconds, and counts until the whole answer is there.
export type Request =
    { method  : String
    , url     : String
    , headers : [(String, String)]
    , body    : String
    , timeout : Int
    }

-- | The names of the headers are in lower case. Several with the same name are one, with ", " between the values, but for set-cookie.
export type Response =
    { status  : Int
    , headers : [(String, String)]
    , body    : String
    }

-- | Why there is no answer, or not the one that the program needs. The text of NoAnswer comes from the host, and is another one on each target.
export type HttpError
    = NoAnswer String -- there is no connection or no such server, or this cannot be asked
    | TimedOut
    | BadStatus Response -- not one from 200 to 299
    | BadBody String -- not the JSON that the program expects


-- | An error in words.
export
errorText : HttpError -> String
errorText e =
    match e
        when NoAnswer why ->
            "no answer: ${why}"
        when TimedOut ->
            "the server did not answer in time"
        when BadStatus response ->
            let
                body = trim response.body
                shown = if length body > mostShown then substring 0 mostShown body ++ "..." else body
            in "the server answered with the status ${response.status}" ++ (if shown == "" then "" else ": " ++ shown)
        when BadBody why ->
            "the answer does not fit: ${why}"

-- how much of a body stands in an error, which can be a whole page
mostShown = 200

test "errorText" =
    let status body = BadStatus (Response { status = 404, headers = [], body = body })
    assert (errorText (NoAnswer "no such host") == "no answer: no such host")
    assert (errorText (status " none\n") == "the server answered with the status 404: none")
    assert (errorText (status "") == "the server answered with the status 404")
    assert (length (errorText (status (encodeString [1, 2, 3] |> repeated 100))) == 244)

repeated : Int -> String -> String
repeated n text = if n == 0 then "" else text ++ repeated (n - 1) text


-- # Requests


-- | A request with a method and a URL, 30 seconds of time, and nothing else yet.
--
--     request "PUT" "https://example.com/cards/1"
--     |> withHeader "Authorization" "Bearer ${token}"
--     |> withJson card
--     |> fetch
export
request : String -> String -> Request
request method url =
    Request { method = method, url = url, headers = [], body = "", timeout = 30000 }

test "request" =
    assert (request "GET" "/a" == Request { method = "GET", url = "/a", headers = [], body = "", timeout = 30000 })


-- | Set a header. It replaces one of the same name.
export
withHeader : String -> String -> Request -> Request
withHeader name value req =
    { req | headers = (name, value) :: filter (\(other, _) -> toLower other != toLower name) req.headers }

test "withHeader" =
    let req = request "GET" "/" |> withHeader "X-A" "1" |> withHeader "X-B" "2" |> withHeader "x-a" "3"
    assert (req.headers == [("x-a", "3"), ("X-B", "2")])


-- | Send a text. GET and HEAD have none.
export
withBody : String -> Request -> Request
withBody body req =
    { req | body = body }

test "withBody" =
    assert ((request "POST" "/" |> withBody "é").body == "é")


-- | Send a value as JSON.
export
withJson : Encode a => a -> Request -> Request
withJson value req =
    req |> withBody (encodeString value) |> withHeader "Content-Type" "application/json"

test "withJson" =
    let req = request "POST" "/" |> withHeader "content-type" "text/plain" |> withJson [1, 2]
    assert (req.body == "[1, 2]")
    assert (req.headers == [("Content-Type", "application/json")])


-- | Wait no longer than a number of milliseconds for the whole answer.
export
withTimeout : Int -> Request -> Request
withTimeout ms req =
    { req | timeout = ms }

test "withTimeout" =
    assert ((request "GET" "/" |> withTimeout 5).timeout == 5)


-- # Answers


-- the status, the headers and the body, or why there is no answer. That is "" if there was no time left
platform exchange : String -> String -> [(String, String)] -> String -> Int -> Result (Int, [(String, String)], String) String

-- a browser cannot count further, which is 24 days
mostTimeout = 2147483647


-- | Send a request, and wait for the answer, whatever its status.
--
-- The handler of an event in a browser cannot wait. It starts an actor for this.
export
fetch : Request -> Result Response HttpError
fetch req =
    let method = toUpper req.method
    in
    if req.timeout <= 0 then
        Err TimedOut
    else if req.body != "" && (method == "GET" || method == "HEAD") then
        Err (NoAnswer "a ${method} request cannot have a body")
    else
        match exchange method req.url req.headers req.body (min req.timeout mostTimeout)
            when Ok (status, headers, body) ->
                Ok (Response { status = status, headers = headers, body = body })
            when Err "" ->
                Err TimedOut
            when Err why ->
                Err (NoAnswer why)

test "fetch what cannot be asked" =
    assert (request "get" "http://localhost/" |> withBody "x" |> fetch == Err (NoAnswer "a GET request cannot have a body"))
    assert (request "GET" "http://localhost/" |> withTimeout 0 |> fetch == Err TimedOut)
    assert (request "GET" "http://" |> fetch |> isNoAnswer)
    assert (request "GET" "http://localhost/" |> withHeader "a b" "" |> fetch |> isNoAnswer)

isNoAnswer : Result Response HttpError -> Bool
isNoAnswer result =
    match result
        when Err (NoAnswer why) ->
            why != ""
        when _ ->
            false


-- | Read the JSON of an answer. It is an error if the status is not one from 200 to 299. No body at all is like null, so it can be () or Nothing.
export
readJson : Decode a => Response -> Result a HttpError
readJson response =
    let isEmpty = trim response.body == ""
    in
    if response.status < 200 || response.status > 299 then
        Err (BadStatus response)
    else
        match decodeString decoder (if isEmpty then "null" else response.body)
            when Ok value ->
                Ok value
            when Err e ->
                Err (BadBody (if isEmpty then "it is empty" else errorToString e))

test "readJson" =
    let answer status body = Response { status = status, headers = [], body = body }
    assert (readJson (answer 200 "[1, 2]") == Ok [1, 2])
    assert (readJson (answer 299 "1") == Ok 1)
    assert (readJson (answer 300 "1") == noNumber (BadStatus (answer 300 "1")))
    assert (readJson (answer 199 "1") == noNumber (BadStatus (answer 199 "1")))
    assert (readJson (answer 200 "x") == noNumber (BadBody "line 1, column 1: expected a value, but found 'x'"))
    assert (readJson (answer 204 "") == Ok ())
    assert (readJson (answer 200 " ") == noNumber (BadBody "it is empty"))

noNumber : HttpError -> Result Int HttpError
noNumber = Err


-- | The value of a header. Upper and lower case make no difference.
export
getHeader : String -> Response -> Maybe String
getHeader name response =
    match filter (\(other, _) -> toLower other == toLower name) response.headers
        when [(_, value)|_] ->
            Just value
        when [] ->
            Nothing

test "getHeader" =
    let response = Response { status = 200, headers = [("content-type", "text/plain"), ("x-a", "1")], body = "" }
    assert (getHeader "X-A" response == Just "1")
    assert (getHeader "x-b" response == Nothing)


-- # JSON


-- | Ask for JSON. The type that the program needs says how to read it.
export
getJson : Decode a => String -> Result a HttpError
getJson url =
    let response <- request "GET" url |> fetch
    in readJson response


-- | Send a value as JSON, and read the JSON that comes back.
export
postJson : (Encode a, Decode b) => String -> a -> Result b HttpError
postJson url value =
    let response <- request "POST" url |> withJson value |> fetch
    in readJson response
