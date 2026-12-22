-- A type with an Eq of its own has no derived Ord. With an Ord of its own too, types that contain it can be ordered.
-- expect:
--   true
--   [ONE, three, Two]
--   LT

import Std:IO (println)
import Std:List (sort)
import Std:String (toLower)

type Name = Name String

impl Show Name where
    show n =
        match n
            when Name text ->
                text

impl Eq Name where
    eq a b =
        match (a, b)
            when (Name x, Name y) ->
                toLower x == toLower y

impl Ord Name where
    compare a b =
        match (a, b)
            when (Name x, Name y) ->
                compare (toLower x) (toLower y)

type Person = { name : Name, age : Int }

export
main _ =
    let
        _ = println "${Name "One" == Name "ONE"}"
        _ = println "${sort [Name "Two", Name "ONE", Name "three"]}"
        _ = println "${compare (Person { name = Name "ONE", age = 1 }) (Person { name = Name "one", age = 2 })}"
    in 0
