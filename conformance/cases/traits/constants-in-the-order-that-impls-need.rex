-- Constants are worked out in an order in which each has what it needs, also if it only
-- needs it through an impl: one that it names, one that it passes on, and one that another
-- impl needs.
-- expect:
--   [unit, unit] <unit: unit> Box unit
--   unit 3

import Std:IO (println)

total = size (Box Unit) + 1

both = show [Unit, Unit]

framed = frame Unit

boxed = show (Box Unit)

type Unit = Unit

type Box a = Box a

trait Size a where
    size : a -> Int
    title : a -> String

impl Size Unit where
    size _ = one
    title _ = name

-- this method uses a constant that uses the impl, but not this method
impl Size (Box a) where
    size b =
        match b
            when Box x ->
                size x + one
    title b =
        match b
            when Box x ->
                title x ++ showInt total

frame x = "<" ++ title x ++ ": " ++ show x ++ ">"

impl Show (Box a) where
    show b =
        match b
            when Box x ->
                "Box " ++ show x

impl Show Unit where
    show _ = name

name = prefix ++ "it"

prefix = "u" ++ "n"

one = two - 1

two = 1 + 1

export
main _ =
    let
        _ = println "${both} ${framed} ${boxed}"
        _ = println (title Unit ++ " " ++ showInt total)
    in 0
