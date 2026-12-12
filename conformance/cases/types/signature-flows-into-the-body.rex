-- What a signature says is known inside lambdas, branches, lists and arguments.
-- expect:
--   Ann Rex
--   [Ann, Bea]
--   4.5 [0.5, 1.5]
--   2

import Std:IO (println)
import Std:List (map, foldl)

type User = { name : String, age : Int }

type Pet = { name : String, kind : String }

type Nested a = Flat a | Nest (Nested [a])

namers : Bool -> (User -> String, Pet -> String)
namers loud =
    if loud then
        (\u -> u.name ++ "!", \p -> p.name ++ "!")
    else
        (\u -> u.name, \p -> p.name)

names : [User] -> [String]
names users = users |> map (\u -> u.name)

total : [Float] -> Float
total xs = xs |> foldl (\a b -> a + b) 0.0

halves : [Float] -> [Float]
halves xs = xs |> map (\x -> x * 0.5)

-- The recursive use is at another type, which only a signature allows.
depth : Nested a -> Int
depth n =
    match n
        when Flat _ ->
            0
        when Nest inner ->
            1 + depth inner

export
main _ =
    let
        ann = User { name = "Ann", age = 1 }
        bea = User { name = "Bea", age = 2 }
        (ofUser, ofPet) = namers false
        _ = println "${ofUser ann} ${ofPet (Pet { name = "Rex", kind = "dog" })}"
        _ = println "${names [ann, bea]}"
        _ = println "${total [1.5, 3.0]} ${halves [1.0, 3.0]}"
        _ = println "${depth (Nest (Nest (Flat [[1]])))}"
    in 0
