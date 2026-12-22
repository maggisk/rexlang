-- The JSON of docs/derive-spec.md, section 5, for every kind of type. All of it is read again as what it was.
-- expect:
--   -7 true
--   9007199254740992 true
--   2 true
--   0.1 true
--   1e+21 true
--   "a \"b\"\n é 😀" true
--   true true
--   null true
--   [] true
--   [[1, 2], [], [3]] true
--   [1, "x"] true
--   [1, [2, 3], "x", false] true
--   "Todo" true
--   "LT" true
--   {"$tag": "Rgb", "0": 1, "1": 2, "2": 3} true
--   {"$tag": "Named", "0": "red"} true
--   {"$tag": "None"} true
--   {"$tag": "Unit", "0": null} true
--   {"$tag": "Just", "0": {"$tag": "Nothing"}} true
--   {"$tag": "Nothing"} true
--   [{"$tag": "Ok", "0": 1}, {"$tag": "Err", "0": "e"}] true
--   {"id": 1, "column": "Done", "due": 2, "at": {"x": 0.5, "y": -1}} true
--   {"id": 1, "column": "Todo", "at": {"x": 0, "y": 0}} true
--   {"v": {"$tag": "Just", "0": 1}} true
--   {"v": 1} true
--   {"m": {"$tag": "Just", "0": 1}} true
--   {"m": {"$tag": "Nothing"}} true
--   {} true
--   {"u": null, "j": null, "o": {"$tag": "Just", "0": null}} true
--   [["a", 1], ["b", 2]] true
--   [[[1, "Todo"], []], [[2, "Done"], [1]]] true
--   {"any": [1, "x", null, {}]} true
--   [1700000000000, -5000, "Monday"] true
--   {"$tag": "Node", "0": {"$tag": "Leaf"}, "1": 1, "2": {"$tag": "Node", "0": {"$tag": "Leaf"}, "1": 2, "2": {"$tag": "Leaf"}}} true
--   {"$tag": "Nest", "0": {"$tag": "Nest", "0": {"$tag": "Flat", "0": [[1, 2], [3]]}}} true
--   {"$tag": "Even", "0": {"$tag": "Odd", "0": {"$tag": "Zero"}}} true
--   {"$tag": "Tag", "0": 5} true

import Std:DateTime (Weekday, Monday, fromMillis, seconds)
import Std:IO (println)
import Std:Json (Encode, Json, JArr, JNull, JNum, JObj, JStr, encodeString)
import Std:Json.Decode (Decode, decodeString, decoder)
import Std:Map as Map
import Std:Maybe as M
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

type Column = Todo | Done
type Color = Rgb Int Int Int | Named String | None | Unit ()
type Point = { x : Float, y : Float }
type Card = { id : Int, column : Column, due : Maybe Int, at : Point }
type Box a = { v : a }
type alias Perhaps a = M.Maybe a
type Inner = { m : Perhaps (Perhaps Int) }
type Nulls = { u : Maybe (), j : Maybe Json, o : Maybe (Maybe ()) }
type Any = { any : Json }
type Tree a = Leaf | Node (Tree a) a (Tree a)
type Nested a = Flat a | Nest (Nested [a])
type Even = Zero | Even Odd
type Odd = Odd Even
type Tag a = Tag Int

check : (Encode a, Decode a, Eq a) => a -> String
check x =
    let text = encodeString x
    in println "${text} ${decodeString decoder text == Ok x}"

export
main _ =
    let
        _ = check (-7)
        _ = check 9007199254740992
        _ = check 2.0
        _ = check 0.1
        _ = check 1000000000000000000000.0
        _ = check "a \"b\"\n é 😀"
        _ = check true
        _ = check ()
        _ = check empty
        _ = check [[1, 2], [], [3]]
        _ = check (1, "x")
        _ = check (1, (2, 3), "x", false)
        _ = check Todo
        _ = check LT
        _ = check (Rgb 1 2 3)
        _ = check (Named "red")
        _ = check None
        _ = check (Unit ())
        _ = check (Just (Just 1) |> M.map (\_ -> nothing))
        _ = check nothing
        _ = check [ok 1, Err "e"]
        _ = check (Card { id = 1, column = Done, due = Just 2, at = Point 0.5 (-1.0) })
        _ = check (Card { id = 1, column = Todo, due = Nothing, at = Point 0.0 0.0 })
        _ = check (Box (Just 1))
        _ = check (Box 1)
        _ = check (Inner (Just (Just 1)))
        _ = check (Inner (Just Nothing))
        _ = check (Inner Nothing)
        _ = check (Nulls (Just ()) (Just JNull) (Just (Just ())))
        _ = check (Map.fromList [("b", 2), ("a", 1)])
        _ = check (Map.fromList [((2, Done), [1]), ((1, Todo), [])])
        _ = check (Any (JArr [JNum 1.0, JStr "x", JNull, JObj []]))
        _ = check (fromMillis 1700000000000, seconds (-5), Monday)
        _ = check (Node Leaf 1 (Node Leaf 2 Leaf))
        _ = check (Nest (Nest (Flat [[1, 2], [3]])))
        _ = check (Even (Odd Zero))
        _ = check tagged
    in 0

empty : [Int]
empty = []

nothing : Maybe Int
nothing = Nothing

ok : a -> Result a String
ok x = Ok x

tagged : Tag (Maybe Int)
tagged = Tag 5
