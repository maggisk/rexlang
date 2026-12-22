-- Everybody can encode an opaque type. Only its module can decode it, or a type that contains it, unless it has an impl that somebody wrote.
-- expect:
--   {"user": {"$tag": "Email", "0": "a@b"}, "token": {"$tag": "Token", "0": 7}}
--   true
--   Ok [Email a@b]
--   [1]: expected an address
--   Ok Marked 1

import Std:IO (println)
import Std:Json (encodeString)
import Std:Json.Decode (Decode, DecodeError, decodeString, decoder, errorToString)
import Std:Result (Result, Ok, Err)
import Email (Email, Marked, Session, Token, make, session, token)

list : Decode a => String -> Result [a] DecodeError
list text = decodeString decoder text

emails : String -> Result [Email] DecodeError
emails text = list text

marked : String -> Result (Marked Token) DecodeError
marked text = decodeString decoder text

export
main _ =
    let
        _ = println (encodeString (Session { user = make "a@b", token = token 7 }))
        _ = println (session "{\"token\": {\"$tag\": \"Token\", \"0\": 7}, \"user\": \"a@b\"}")
        _ = println (emails "[\"a@b\"]")
        _ =
            match emails "[\"a@b\", \"a\"]"
                when Ok _ ->
                    println "it worked"
                when Err e ->
                    println (errorToString e)
        _ = println (marked "{\"$tag\": \"Marked\", \"0\": 1}")
    in 0
