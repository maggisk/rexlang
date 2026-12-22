-- An impl that somebody writes takes the place of the derived one, also in other types. A decoder can use itself in a function. An impl for something
-- that JSON cannot have makes types that contain it work.
-- expect:
--   {"at": "1:30", "color": "#red", "f": "f"}
--   Ok Visit { at = Time 1 30, color = Color red, f = Fun <function> }
--   at: expected a time
--   Ok Tree a [Tree b [], Tree c []]
--   own Card 1
--   Ok Other 1

import Std:IO (println)
import Std:Json (Encode, encodeString, JStr)
import Std:Json.Decode (Decode, andThen, decoder, errorToString, fail, field, list, map, map2, string, succeed)
import Std:Maybe (Just, Nothing)
import Std:Result (Ok, Err)
import Std:String (parseInt, split)

type Time = Time Int Int

impl Encode Time where
    encode t =
        match t
            when Time h m ->
                JStr "${h}:${m}"

impl Decode Time where
    decoder =
        string |> andThen \s ->
            match split ":" s |> parts
                when Just t ->
                    succeed t
                when _ ->
                    fail "expected a time"

parts texts =
    match texts
        when [h, m] ->
            match (parseInt h, parseInt m)
                when (Just x, Just y) ->
                    Just (Time x y)
                when _ ->
                    Nothing
        when _ ->
            Nothing

type Color = Color String

impl Encode Color where
    encode c =
        match c
            when Color name ->
                JStr ("#" ++ name)

impl Decode Color where
    decoder = map (\s -> Color "red") string

type Fun = Fun (Int -> Int)

impl Encode Fun where
    encode _ = JStr "f"

impl Decode Fun where
    decoder = succeed (Fun (\n -> n))

type Visit = { at : Time, color : Color, f : Fun }

type Tree = Tree String [Tree]

impl Decode Tree where
    decoder = map2 Tree (field "name" string) (field "kids" (succeed () |> andThen (\_ -> list decoder)))

-- A trait of one's own can have a method called decode, and an impl of it comes before what every type has.
trait Read a where
    decode : a -> String

type Card = Card Int

impl Read Card where
    decode c = "own ${c}"

type Other = Other Int

export
main _ =
    let
        visit = Visit { at = Time 1 30, color = Color "red", f = Fun (\n -> n) }
        _ = println (encodeString visit)
        _ = println (Visit:decode (encodeString visit))
        _ =
            match Visit:decode "{\"at\": \"x\"}"
                when Ok _ ->
                    println "it worked"
                when Err e ->
                    println (errorToString e)
        _ = println (Tree:decode "{\"name\": \"a\", \"kids\": [{\"name\": \"b\", \"kids\": []}, {\"name\": \"c\", \"kids\": []}]}")
        _ = println (Card:decode (Card 1))
        _ = println (Other:decode "{\"$tag\": \"Other\", \"0\": 1}")
    in 0
