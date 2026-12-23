import Std:List (length)


export type Point = { x : Int, y : Int }


export platform label : String

export
platform move : Point -> Point

-- The definitions can be more general than this
export platform fold : (Int -> Int -> Int)
    -> Int
    -> [Int]
    -> Int

platform join : Show a => String -> a -> String

platform isOdd : Int -> Bool

export platform countDown : Int -> Int

-- Nothing uses this
platform unused : a -> [a]


export
describe : Int -> String
describe n = join ": " n

export
summary items = join "${length items} items, " items

separator = ""

export
isEven : Int -> Bool
isEven n = if n == 0 then true else isOdd (n - 1)
