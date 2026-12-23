import Std:List (foldl)


label = "small"

move p = { p | x = p.x + step, y = p.y + step }

step = 1

join : Show b => String -> b -> String
join between value =
    if between == ": " then "${label}: ${value}" else "${separator}${between}${value}"

fold : (Int -> Int -> Int) -> Int -> [Int] -> Int
fold f start list = foldl (\sum n -> f n sum) start list

isOdd n = if n == 0 then false else isEven (n - 1)

countDown n = if n == 0 then 10 else countDown (n - 1)

unused x = [x]
