-- The parts of an expression are worked out from left to right, before anything is
-- done with them.
-- expect:
--   operands
--   1
--   2
--   3
--   7
--   comparison
--   1
--   2
--   true
--   function and arguments
--   function
--   1
--   2
--   add
--   3
--   known function
--   1
--   2
--   add
--   3
--   pipe
--   1
--   2
--   add
--   3
--   pipe into a value
--   1
--   function
--   2
--   add
--   3
--   pipes
--   1
--   2
--   add
--   3
--   add
--   6
--   constructor
--   1
--   2
--   1 2
--   list
--   1
--   2
--   3
--   [1, 2, 3]
--   cons
--   1
--   rest
--   [1, 2]
--   tuple
--   1
--   2
--   (1, 2)
--   record
--   2
--   1
--   1 2
--   update
--   record
--   2
--   1
--   1 2
--   one change
--   record
--   2
--   0 2
--   string
--   1
--   2
--   1 and 2
--   append
--   left
--   right
--   ab
--   match
--   value
--   1
--   arm
--   one

import Std:IO (println)

type Pair = Pair Int Int

type Point = { x : Int, y : Int }

say word value =
    let _ = println word
    in value

num n = say (showInt n) n

add a b = say "add" (a + b)

point p = showInt p.x ++ " " ++ showInt p.y

export
main _ =
    let
        _ = println "operands"
        _ = println (showInt (num 1 + num 2 * num 3))
        _ = println "comparison"
        _ = println (showBool (num 1 < num 2))
        _ = println "function and arguments"
        _ = println (showInt ((say "function" add) (num 1) (num 2)))
        _ = println "known function"
        _ = println (showInt (add (num 1) (num 2)))
        _ = println "pipe"
        _ = println (showInt (num 1 |> add (num 2)))
        _ = println "pipe into a value"
        _ = println (showInt (num 1 |> (say "function" add) (num 2)))
        _ = println "pipes"
        _ = println (num 1 |> add (num 2) |> add (num 3) |> showInt)
        _ = println "constructor"
        _ = println (pair (Pair (num 1) (num 2)))
        _ = println "list"
        _ = println (show [num 1, num 2, num 3])
        _ = println "cons"
        _ = println (show (num 1 :: say "rest" [2]))
        _ = println "tuple"
        _ = println (show (num 1, num 2))
        _ = println "record"
        _ = println (point (Point { y = num 2, x = num 1 }))
        _ = println "update"
        _ = println (point { (say "record" (Point 0 0)) | y = num 2, x = num 1 })
        _ = println "one change"
        _ = println (point { (say "record" (Point 0 0)) | y = num 2 })
        _ = println "string"
        _ = println "${num 1} and ${num 2}"
        _ = println "append"
        _ = println (say "left" "a" ++ say "right" "b")
        _ = println "match"
        _ = println (found (say "value" 1))
    in 0

pair p =
    match p
        when Pair a b ->
            showInt a ++ " " ++ showInt b

showBool b = if b then "true" else "false"

found x =
    match num x
        when 1 ->
            say "arm" "one"
        when _ ->
            "other"
