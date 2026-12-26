-- One program can ask servers and be one. Both modules have a Request and a Response, and these are different types.
-- expect:
--   GET /cards
--   PUT https://example.com/cards
--   200 201
--   no answer: a GET request cannot have a body
import Std:Http.Client as Client
import Std:Http.Server (Request, Response, ok)
import Std:IO (println)
import Std:Result (Result, Ok, Err)

-- a handler that passes a question on
handler : Request -> Response
handler req =
    match Client.request req.method "https://example.com${req.path}" |> Client.withBody req.body |> Client.fetch
        when Ok answer ->
            Response { status = answer.status, headers = [], body = answer.body }
        when Err e ->
            ok (Client.errorText e)

described : Client.Request -> String
described (Client.Request { method = method, url = url }) =
    "${method} ${url}"

main _ =
    let
        comes = Request { method = "GET", path = "/cards", headers = [], body = "x", query = [] }
        answer = Client.Response { status = 201, headers = [], body = "" }
        println "${comes.method} ${comes.path}"
        println (described (Client.request "PUT" "https://example.com/cards"))
        println "${(ok "").status} ${answer.status}"
        println (handler comes).body
    in 0
