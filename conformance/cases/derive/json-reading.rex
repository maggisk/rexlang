-- What a derived decoder accepts apart from what encode writes, and what its errors say.
-- expect:
--   Ok [Todo, Todo, Done]
--   Ok [None, None, Named x]
--   Ok Card { id = 1, column = Done, due = Nothing, tags = [a] }
--   Ok Card { id = 1, column = Done, due = Nothing, tags = [] }
--   Ok Card { id = 1, column = Done, due = Just 3, tags = [] }
--   Ok Free { j = Just JNull, u = Just (), f = Nothing }
--   Ok Free { j = Nothing, u = Nothing, f = Nothing }
--   Ok [(1, c), (2, b)]
--   line 1, column 2: expected a value, but the text ends here
--   expected an Object
--   id: field 'id' not found
--   id: expected an Int
--   id: expected an Int but got a Float
--   id: expected an Int but got 9007199254740992: Json has an Int exactly only from -(2^53 - 1) to 2^53 - 1
--   id: expected an Int but got -1e+300: Json has an Int exactly only from -(2^53 - 1) to 2^53 - 1
--   due: expected an Int
--   column: expected one of the constructors Todo, Done, but got "todo"
--   column: expected one of the constructors Todo, Done, but got "$tag": "Doing"
--   column: expected one of the constructors Todo, Done, but got "$tag": 1
--   column: expected one of the constructors Todo, Done, but got an Object without "$tag"
--   column: expected one of the constructors Todo, Done, but got something else
--   tags.[1]: expected a String
--   tags: expected an Array
--   cards.[1].id: expected an Int
--   [0].[1]: expected an Array with 2 elements, but got 1
--   [1].[0]: expected an Int
--   [0].1: field '1' not found
--   [0].1: expected a Bool
--   expected a Float
--   expected null
--   path [cards, [0], column], value JNum 1.0

import Std:IO (println)
import Std:Json (Json)
import Std:Json.Decode (DecodeError, decodeString, decoder, errorToString)
import Std:Map as Map
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type Column = Todo | Done
type Color = Rgb Int Bool | Named String | None
type Card = { id : Int, column : Column, due : Maybe Int, tags : [String] }
type Board = { cards : [Card] }
type Free = { j : Maybe Json, u : Maybe (), f : Maybe Float }

columns : String -> Result [Column] DecodeError
columns s = decodeString List:decoder s

colors : String -> Result [Color] DecodeError
colors s = List:decode s

pairs : String -> Result [(Int, (Int, Int))] DecodeError
pairs s = List:decode s

mapOf : String -> Result (Map.Map Int String) DecodeError
mapOf s = Map.Map:decode s

unit : String -> Result () DecodeError
unit s = decodeString decoder s

why result =
    match result
        when Ok _ ->
            println "it worked"
        when Err e ->
            println (errorToString e)

card rest = "{\"id\": 1, \"column\": \"Done\", \"tags\": []${rest}}"

export
main _ =
    let
        _ = println (columns "[\"Todo\", {\"$tag\": \"Todo\"}, {\"x\": 1, \"$tag\": \"Done\"}]")
        _ = println (colors "[\"None\", {\"$tag\": \"None\", \"0\": 1}, {\"0\": \"x\", \"$tag\": \"Named\"}]")
        _ = println (Card:decode "{\"new\": {\"a\": 1}, \"tags\": [\"a\"], \"column\": \"Done\", \"id\": 1}")
        _ = println (Card:decode (card ", \"due\": null"))
        _ = println (Card:decode (card ", \"due\": 3"))
        _ = println (Free:decode "{\"j\": null, \"u\": null, \"f\": null}")
        _ = println (Free:decode "{}")
        _ =
            match mapOf "[[2, \"a\"], [1, \"c\"], [2, \"b\"]]"
                when Ok m ->
                    println "Ok ${Map.toList m}"
                when Err e ->
                    println (errorToString e)
        _ = why (Card:decode "[")
        _ = why (Card:decode "[]")
        _ = why (Card:decode "{}")
        _ = why (Card:decode "{\"id\": \"1\"}")
        _ = why (Card:decode "{\"id\": 1.5}")
        _ = why (Card:decode "{\"id\": 9007199254740993}")
        _ = why (Card:decode "{\"id\": -1e300}")
        _ = why (Card:decode (card ", \"due\": \"soon\""))
        _ = why (Card:decode "{\"id\": 1, \"column\": \"todo\"}")
        _ = why (Card:decode "{\"id\": 1, \"column\": {\"$tag\": \"Doing\"}}")
        _ = why (Card:decode "{\"id\": 1, \"column\": {\"$tag\": 1}}")
        _ = why (Card:decode "{\"id\": 1, \"column\": {}}")
        _ = why (Card:decode "{\"id\": 1, \"column\": 1}")
        _ = why (Card:decode "{\"id\": 1, \"column\": \"Done\", \"tags\": [\"a\", 2]}")
        _ = why (Card:decode "{\"id\": 1, \"column\": \"Done\", \"tags\": {}}")
        _ = why (Board:decode "{\"cards\": [${card ""}, {\"id\": true}]}")
        _ = why (pairs "[[1, [2]]]")
        _ = why (pairs "[[1, [2, 3]], [null, [2, 3]]]")
        _ = why (colors "[{\"$tag\": \"Rgb\", \"0\": 1}]")
        _ = why (colors "[{\"$tag\": \"Rgb\", \"1\": 1, \"0\": 1}]")
        _ = why (Float:decode "null")
        _ = why (unit "1")
    in
    match Board:decode "{\"cards\": [{\"id\": 1, \"column\": 1}]}"
        when Ok _ ->
            1
        when Err e ->
            let _ = println "path ${e.path}, value ${e.value}"
            in 0
