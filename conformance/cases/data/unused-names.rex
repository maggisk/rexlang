-- Unused names are no error.
-- expect:
--   working
--   3 2 T 1

import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Std:List (map)

second m =
    match m
        when Just n ->
            let
                a = n
                b = 2
            in b
        when Nothing ->
            0

type T = T

impl Show T where
    show t = "T"

local x =
    let
        helper y = y + x
        other = helper 1
        result = println "working"
    in
    let rec
        even n = n == 0 || odd (n - 1)
        and odd n = n != 0 && even (n - 1)
    in ()

type User = { name : String, age : Int }

values n =
    let
        list = [1, n]
        none = []
        record = User { name = "Ann", age = n }
        older = { record | age = 2 }
        nothing = Nothing
        just = Just n
        constructor = Just
        tuple = (n, "a")
        text = "a"
        shown = "${n}"
        number = 1.5
        less = -n
        yes = true
        same = n == 1
        unit = ()
        more = 1 :: []
        choice = if n == 1 then [n] else []
        arm =
            match n
                when 1 ->
                    Nothing
                when _ ->
                    Just 1
        block =
            let x = n
            in [x]
        function = map (\x -> x + 1)
        method = show
        ignored = n
    in n

unusedList = [1, 2]

unusedRecord = User { name = "Bo", age = 1 }

_ = [1]

_ = User { name = "Bo", age = 1 }

_ = Just 1

export
main _ =
    let
        unused = 5
        used = 3
        _ = local 1
        _ = println "${used} ${second (Just 1)} ${show T} ${values 1}"
    in 0
