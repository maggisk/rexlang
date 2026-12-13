-- The constructors of a list are called Cons and Nil in many programs. Those
-- have nothing to do with the built-in list.
-- expect:
--   12.
--   cons(1, cons(2, nil))
--   nil
--   [1, 2]
--   2 100 0 100
--   stream list
--   Cons 1 Nil
--   Nil
--   [1, 2]
--   [Cons 1 Nil, Nil]
--   true false

import Std:IO (println)
import Std:Stream as S

type IntList = Nil | Cons Int IntList

impl Show IntList where
    show l =
        match l
            when Nil ->
                "."
            when Cons n rest ->
                show n ++ show rest

type Chain a = End | Link a (Chain a)

impl Show (Chain a) where
    show l =
        match l
            when End ->
                "nil"
            when Link x rest ->
                "cons(${show x}, ${show rest})"

trait Size a where
    size : a -> Int

impl Size (List a) where
    size _ = 100

impl Size IntList where
    size l =
        match l
            when Nil ->
                0
            when Cons _ rest ->
                1 + size rest

trait Describe a where
    describe : a -> String

impl Describe (List a) where
    describe _ = "list"

impl Describe (S.Stream a) where
    describe _ = "stream"

export
main _ =
    let
        two = Cons 1 (Cons 2 Nil)
        _ = println (show two)
        _ = println (show (Link 1 (Link 2 End)))
        _ = println (show End)
        _ = println (show [1, 2])
        _ = println "${size two} ${size [1, 2]} ${size Nil} ${size [two]}"
        _ = println "${describe (S.fromList [1, 2])} ${describe [1, 2]}"
        _ = println "${Cons 1 Nil}"
        _ = println "${Nil}"
        _ = println "${[1, 2]}"
        _ = println "${[Cons 1 Nil, Nil]}"
        _ = println "${two == Cons 1 (Cons 2 Nil)} ${two == Nil}"
    in 0
