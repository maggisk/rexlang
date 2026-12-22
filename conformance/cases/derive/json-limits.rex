-- The values that do not come back from JSON as they were: Ints beyond 2^53 - 1, NaN and infinity, and what is deeper than 500 levels. A list is one
-- level, however long it is. A derived decoder takes all 500 levels on both targets, also where each has many fields or constructors.
-- expect:
--   9007199254740992
--   expected an Int but got 9007199254740996: Json has an Int exactly only from -(2^53 - 1) to 2^53 - 1
--   {"f": null} F { f = Nothing }
--   {"f": null} F { f = Nothing }
--   [null, null, 1.5]
--   [0]: expected a Float
--   500 true
--   line 1, column 4501: there are more than 500 lists and objects inside each other
--   500 true true true true
--   100000 true
--   100000 true

import Std:IO (println)
import Std:Json (Encode, encodeString)
import Std:Json.Decode (Decode, DecodeError, decodeString, decoder, errorToString)
import Std:List as List
import Std:Map as Map
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type F = { f : Maybe Float }
type Chain = { next : Maybe Chain }
type Folder = { name : String, inside : Inside, a : Maybe Int, b : Int, c : Int, d : [Int], e : (Int, Int), f : String, g : Int, h : Int, i : Int, j : Int, k : Int, l : Int, m : Int, n : Int, o : Int, p : Int }
type Inside = { folders : [Folder] }
type Expr = Num Int | Neg Expr | Add Expr Expr | Sub Expr Expr | Mul Expr Expr | Div Expr Expr | If Expr Expr Expr | Let String Expr Expr | Call String [Expr] | Pair (Expr, Expr)
type Rose a = Rose a [Rose a]
type Table = { rows : Map.Map Int Table }

floats : String -> Result [Float] DecodeError
floats s = decodeString decoder s

same : (Encode a, Decode a, Eq a) => a -> Bool
same x = decodeString decoder (encodeString x) == Ok x

times n f x =
    if n == 0 then
        x
    else
        times (n - 1) f (f x)

chain n = times (n - 1) (\c -> Chain (Just c)) (Chain Nothing)

folder inside = Folder { name = "x", inside = inside, a = Just 1, b = 1, c = 1, d = [], e = (1, 2), f = "", g = 1, h = 1, i = 1, j = 1, k = 1, l = 1, m = 1, n = 1, o = 1, p = 1 }

export
main _ =
    let
        nan = 0.0 / 0.0
        big = 9007199254740995
        _ = println (encodeString (big + 1 - 4))
        _ =
            match Int:decode (encodeString big)
                when Ok n ->
                    println "${n}"
                when Err e ->
                    println (errorToString e)
        back x =
            let text = encodeString x
            in
            match F:decode text
                when Ok y ->
                    println "${text} ${y}"
                when Err e ->
                    println (errorToString e)
        _ = back (F (Just nan))
        _ = back (F (Just (1.0 / 0.0)))
        text = encodeString [nan, 0.0 - 1.0 / 0.0, 1.5]
        _ = println text
        _ =
            match floats text
                when Ok fs ->
                    println "${fs}"
                when Err e ->
                    println (errorToString e)
        _ = println "500 ${same (chain 500)}"
        _ =
            match Chain:decode (encodeString (chain 501))
                when Ok _ ->
                    println "it worked"
                when Err e ->
                    println (errorToString e)
        folders = times 165 (\f -> folder (Inside [f])) (folder (Inside []))
        expr = times 160 (\e -> Neg (Call "f" [Num 1, e])) (Num 1)
        rose = times 249 (\r -> Rose "x" [r]) (Rose "" [])
        table = times 165 (\t -> Table (Map.fromList [(1, t)])) (Table Map.empty)
        _ = println "500 ${same folders} ${same expr} ${same rose} ${same table}"
        long = List.range 0 100000 |> List.map (\i -> (i, "x", Num i))
        _ = println "${List.length long} ${same long}"
        manyRows = List.range 0 100000 |> List.map (\i -> (i, [i])) |> Map.fromList
        _ = println "${Map.size manyRows} ${same manyRows}"
    in 0
