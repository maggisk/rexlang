-- Asking an HTTP server, and reading JSON of a declared type.
--
--     rex examples/http_client.rex golang/go
import Std:Http.Client (HttpError, NoAnswer, Request, Response, errorText, getJson, readJson, request, withHeader, withJson, withTimeout)
import Std:IO (println)
import Std:Result (Result, Ok, Err)

type Repo = { full_name : String, stargazers_count : Int }

-- | fetch and what is made of it wait for the answer. `<-` passes an error on.
stars : String -> Result Int HttpError
stars name =
    let repo <- getJson "https://api.github.com/repos/${name}"
    in Ok repo.stargazers_count

-- | What is more than a simple GET or POST is put together. fetch sends it.
rename : String -> Repo -> Request
rename token repo =
    request "PATCH" "https://api.github.com/repos/${repo.full_name}"
    |> withHeader "Authorization" "Bearer ${token}"
    |> withJson repo
    |> withTimeout 5000

test "a request" =
    let req = rename "abc" (Repo "a/b" 1)
    assert (req.url == "https://api.github.com/repos/a/b")
    assert (req.body == "{\"full_name\": \"a/b\", \"stargazers_count\": 1}")
    assert (req.headers == [("Content-Type", "application/json"), ("Authorization", "Bearer abc")])

test "an answer" =
    let answer = Response { status = 200, headers = [], body = "{\"full_name\": \"a/b\", \"stargazers_count\": 1}" }
    assert (readJson answer == Ok (Repo "a/b" 1))

main args =
    match args
        when [name] ->
            (match stars name
                when Ok n ->
                    let println "${name} has ${n} stars"
                    in 0
                when Err e ->
                    let println (errorText e)
                    in 1)
        when _ ->
            let println "which repository? Write it as golang/go"
            in 1
