-- There is no impl of Show for a function, but a value with one in it can be shown.
-- expect:
--   Config { name = a, onClick = <function>, others = [<function>, <function>], last = Just <function> }
--   Handler <function> 2 <function>
--   Inside Box <function> (1, <function>)
--   [Config { name = a, onClick = <function>, others = [], last = Nothing }]
--   Cons 1 <function>

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Stream as S

type Config a = { name : a, onClick : Int -> a, others : [a -> a], last : Maybe (() -> Int) }

type Handler = Handler (Int -> Int) Int (Int -> Int -> Int)

type Box a = Box a

type Inside = Inside (Box (Int -> Int)) (Int, Int -> Int)

export
main _ =
    let
        _ = println (show (Config { name = "a", onClick = \_ -> "b", others = [\x -> x, \x -> x], last = Just (\_ -> 1) }))
        _ = println (show (Handler (\x -> x) 2 (\x y -> x + y)))
        _ = println (show (Inside (Box (\x -> x)) (1, \x -> x)))
        _ = println (show [Config { name = "a", onClick = \_ -> "b", others = [], last = Nothing }])
        _ = println (show (S.fromList [1, 2]))
    in 0
