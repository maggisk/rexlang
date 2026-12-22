-- A constant that decodes comes after all constants that the decoder needs, also through derived impls. A decoder that uses itself the way the
-- error suggests takes all 500 levels too.
-- expect:
--   making prefix
--   making first
--   Ok Shop { best = Item >a, all = [Item >b] }
--   500 levels: 250

import Std:IO (println)
import Std:Json.Decode (Decode, DecodeError, andThen, decoder, decodeString, field, list, map, string, succeed)
import Std:Result (Result, Ok, Err)
import Std:String (repeat)

first : Result Shop DecodeError
first =
    let _ = println "making first"
    in Shop:decode "{\"all\": [\"b\"], \"best\": \"a\"}"

type Shop = { best : Item, all : [Item] }

type Item = Item String

impl Decode Item where
    decoder = map (\s -> Item (prefix ++ s)) string

prefix =
    let _ = println "making prefix"
    in ">"

type Folder = Folder [Folder]

impl Decode Folder where
    decoder = succeed () |> andThen (\_ -> map Folder (field "in" (list decoder)))

depth folder =
    match folder
        when Folder [inner] ->
            1 + depth inner
        when Folder _ ->
            1

export
main _ =
    let
        _ = println first
    in
    match Folder:decode (repeat 249 "{\"in\": [" ++ "{\"in\": []}" ++ repeat 249 "]}")
        when Ok folder ->
            let _ = println "500 levels: ${depth folder}"
            in 0
        when Err e ->
            let _ = println e
            in 1
