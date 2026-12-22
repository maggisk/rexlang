-- parse takes 500 lists and objects inside each other, and a decoder that uses itself can take all of them on both targets. stringify writes any
-- number of levels.
-- expect:
--   depth 500
--   line 1, column 501: there are more than 500 lists and objects inside each other
--   names 250
--   200000 100000
--   450004 true

import Std:IO (println)
import Std:Json (Json, JArr, JNull, JObj, parse, stringify)
import Std:Json.Decode as D
import Std:List as List
import Std:Result (Ok, Err)
import Std:String (repeat, length)

type Tree = Node [Tree]

tree : () -> D.Decoder Tree
tree _ = D.Decoder \json -> D.run (D.map Node (D.list (tree ()))) json

depth t =
    match t
        when Node items ->
            1 + List.foldl (\n x -> let d = depth x in if d > n then d else n) 0 items

type Folder = { name : String, folders : [Folder] }

folder : () -> D.Decoder Folder
folder _ = D.Decoder \json -> D.run (D.map2 Folder (D.field "name" D.string) (D.field "folders" (D.list (folder ())))) json

names f = 1 + List.foldl (\n inner -> n + names inner) 0 f.folders

read decoder size text =
    match D.decodeString decoder text
        when Ok value ->
            size value
        when Err e ->
            D.errorToString e

nest n json =
    if n == 0 then
        json
    else
        nest (n - 1) (if n % 2 == 0 then JArr [json] else JObj [("a", json)])

export
main _ =
    let
        lists n = repeat n "[" ++ repeat n "]"
        _ = println (read (tree ()) (\t -> "depth ${depth t}") (lists 500))
        _ = println (read (tree ()) (\t -> "depth ${depth t}") (lists 501))
        folders = repeat 249 "{\"name\": \"a\", \"folders\": [" ++ "{\"name\": \"\", \"folders\": []}" ++ repeat 249 "]}"
        _ = println (read (folder ()) (\f -> "names ${names f}") folders)
        -- a list is one level, however long it is
        long = List.repeat 100000 (JArr [])
        _ =
            match parse (stringify (JArr long))
                when Ok (JArr items) ->
                    println "${2 * List.length items} ${List.length long}"
                when _ ->
                    println "no list"
        deep = nest 100000 JNull |> stringify
        _ = println "${length deep} ${length (stringify (nest 499 JNull)) > 0}"
    in 0
