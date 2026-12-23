import Std:List (foldl)


label = "small"

export
move (Point { x = a, y = b }) = Point (a + 1) (b + 1)

join between value =
    let text = "${value}"
    in if between == ": " then label ++ between ++ text else separator ++ between ++ text

fold : (Int -> Int -> Int) -> Int -> [Int] -> Int
fold f start list =
    match list
        when [] ->
            start
        when [n | rest] ->
            fold f (f n start) rest

isOdd n = if n == 0 then false else isEven (n - 1)

-- | In two functions
countDown n = if n == 0 then 10 else further n

further n = countDown (n - 1)

unused x = [x]
