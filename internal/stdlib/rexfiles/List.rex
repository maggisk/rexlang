-- Most functions here build their result from the end, or build it the other way round and
-- then reverse it. That takes no stack, so lists can be as long as memory allows.

import Std:Math (fromInt)
import Std:Maybe (Maybe, Just, Nothing)


-- # Query


-- | Determine the length of a list.
--
--     length [1, 2, 3] == 3
--
export
length : [a] -> Int
length lst =
    let rec go n xs =
        match xs
            when [] ->
                n
            when [_|t] ->
                go (n + 1) t
    in
    go 0 lst

test "length" =
    assert (length [] == 0)
    assert (length [1, 2, 3] == 3)


-- | Return true if the list is empty.
--
--     isEmpty [] == true
--
export
isEmpty : [a] -> Bool
isEmpty lst =
    match lst
        when [] ->
            true
        when _ ->
            false

test "isEmpty" =
    assert (isEmpty [])
    assert ([1] |> isEmpty |> not)


-- # Deconstruct


-- | Extract the first element of a list, or Nothing if empty.
--
--     head [1, 2, 3] == Just 1
--     head [] == Nothing
--
export
head : [a] -> Maybe a
head lst =
    match lst
        when [h|_] ->
            Just h
        when [] ->
            Nothing

test "head" =
    assert (head [1, 2, 3] == Just 1)
    assert (head [] == Nothing)


-- | Extract the rest of the list after the first element, or Nothing if empty.
--
--     tail [1, 2, 3] == Just [2, 3]
--     tail [] == Nothing
--
export
tail : [a] -> Maybe [a]
tail lst =
    match lst
        when [_|t] ->
            Just t
        when [] ->
            Nothing

test "tail" =
    assert (tail [1, 2, 3] == Just [2, 3])
    assert (tail [1] == Just [])
    assert (tail [] == Nothing)


-- | Get the last element of a list, or Nothing if empty.
--
--     last [1, 2, 3] == Just 3
--     last [] == Nothing
--
export
last : [a] -> Maybe a
last lst =
    match lst
        when [x] ->
            Just x
        when [_|t] ->
            last t
        when [] ->
            Nothing

test "last" =
    assert (last [1, 2, 3] == Just 3)
    assert (last [1] == Just 1)
    assert (last [] == Nothing)


-- | Return all elements except the last, or Nothing if empty.
--
--     init [1, 2, 3] == Just [1, 2]
--     init [] == Nothing
--
export
init : [a] -> Maybe [a]
init lst =
    match reverse lst
        when [_|rest] ->
            Just (reverse rest)
        when [] ->
            Nothing

test "init" =
    assert (init [1, 2, 3] == Just [1, 2])
    assert (init [1] == Just [])
    assert (init [] == Nothing)


-- | Get the element at a zero-based index, or Nothing if out of bounds.
--
--     nth 1 [10, 20, 30] == Just 20
--
export
nth : Int -> [a] -> Maybe a
nth n lst =
    match lst
        when [] ->
            Nothing
        when [h|t] ->
            if n == 0 then
                Just h
            else
                nth (n - 1) t

test "nth" =
    assert (nth 0 [10, 20, 30] == Just 10)
    assert (nth 2 [10, 20, 30] == Just 30)
    assert (nth 5 [10, 20, 30] == Nothing)


-- # Fold


-- | Reduce a list from the left.
--
--     foldl (\acc x -> acc + x) 0 [1, 2, 3] == 6
--
export
foldl : (b -> a -> b) -> b -> [a] -> b
foldl f acc lst =
    match lst
        when [] ->
            acc
        when [h|t] ->
            foldl f (f acc h) t

test "foldl" =
    assert (foldl (\acc x -> acc + x) 0 [1, 2, 3] == 6)


-- | Reduce a list from the right.
--
--     foldr (\x acc -> x :: acc) [] [1, 2, 3] == [1, 2, 3]
--
export
foldr : (a -> b -> b) -> b -> [a] -> b
foldr f acc lst =
    let rec go result xs =
        match xs
            when [] ->
                result
            when [h|t] ->
                go (f h result) t
    in
    go acc (reverse lst)

test "foldr" =
    assert ([1, 2, 3] |> foldr (\x acc -> x :: acc) [] |> head == Just 1)


-- | Reduce a list using the first element as the initial accumulator.
-- Crashes on empty list.
--
--     foldl1 (\a b -> a + b) [1, 2, 3] == 6
--
export
foldl1 : (a -> a -> a) -> [a] -> a
foldl1 f lst =
    match lst
        when [] ->
            error "foldl1: empty list"
        when [h|t] ->
            foldl f h t

test "foldl1" =
    assert (foldl1 (\a b -> a + b) [1, 2, 3] == 6)
    assert (foldl1 (\a b -> a + b) [42] == 42)


-- # Aggregate


-- | Sum all numbers in a list.
--
--     sum [1, 2, 3, 4, 5] == 15
--
export
sum : Num a => [a] -> a
sum lst =
    foldl (\acc x -> acc + x) (fromInt 0) lst

test "sum" =
    assert (sum [1, 2, 3, 4, 5] == 15)
    assert (sum [1.5, 2.5] == 4.0)
    assert (sum [] == 0)


-- | Multiply all numbers in a list.
--
--     product [1, 2, 3, 4] == 24
--
export
product : Num a => [a] -> a
product lst =
    foldl (\acc x -> acc * x) (fromInt 1) lst

test "product" =
    assert (product [1, 2, 3, 4] == 24)
    assert (product [1.5, 2.0] == 3.0)
    assert (product [] == 1)


-- | Determine if any elements satisfy the predicate.
--
--     any (\x -> x > 3) [1, 2, 3, 4] == true
--
export
any : (a -> Bool) -> [a] -> Bool
any pred lst =
    foldl (\acc x -> acc || pred x) false lst

test "any" =
    assert (any (\x -> x > 3) [1, 2, 3, 4])
    assert ([1, 2, 3] |> any (\x -> x > 10) |> not)


-- | Determine if all elements satisfy the predicate.
--
--     all (\x -> x > 0) [1, 2, 3] == true
--
export
all : (a -> Bool) -> [a] -> Bool
all pred lst =
    foldl (\acc x -> acc && pred x) true lst

test "all" =
    assert (all (\x -> x > 0) [1, 2, 3])
    assert ([1, 2, 3] |> all (\x -> x > 2) |> not)


-- | Return the largest element, or Nothing for empty lists. Requires Ord.
--
--     maximum [3, 1, 4, 1, 5] == Just 5
--
export
maximum : Ord a => [a] -> Maybe a
maximum lst =
    match lst
        when [] ->
            Nothing
        when [h|t] ->
            Just (foldl (\a b ->
                match compare a b
                    when GT ->
                        a
                    when _ ->
                        b) h t)

test "maximum" =
    assert (maximum [3, 1, 4, 1, 5] == Just 5)
    assert (maximum [] == Nothing)


-- | Return the smallest element, or Nothing for empty lists. Requires Ord.
--
--     minimum [3, 1, 4, 1, 5] == Just 1
--
export
minimum : Ord a => [a] -> Maybe a
minimum lst =
    match lst
        when [] ->
            Nothing
        when [h|t] ->
            Just (foldl (\a b ->
                match compare a b
                    when LT ->
                        a
                    when _ ->
                        b) h t)

test "minimum" =
    assert (minimum [3, 1, 4, 1, 5] == Just 1)
    assert (minimum [] == Nothing)


-- # Create


-- | Create a list with n copies of a value.
--
--     repeat 3 0 == [0, 0, 0]
--
export
repeat : Int -> a -> [a]
repeat n x =
    let rec go acc left =
        if left <= 0 then
            acc
        else
            go (x :: acc) (left - 1)
    in
    go [] n

test "repeat" =
    assert (sum (repeat 5 1) == 5)
    assert (length (repeat 0 99) == 0)


-- | Create a list of integers from start (inclusive) to stop (exclusive).
--
--     range 1 5 == [1, 2, 3, 4]
--
export
range : Int -> Int -> [Int]
range start stop =
    let rec go acc end =
        if start >= end then
            acc
        else
            go (end - 1 :: acc) (end - 1)
    in
    go [] stop

test "range" =
    assert (sum (range 1 6) == 15)
    assert (length (range 3 3) == 0)


-- # Transform


-- | Apply a function to every element of a list.
--
--     map (\x -> x * 2) [1, 2, 3] == [2, 4, 6]
--
export
map : (a -> b) -> [a] -> [b]
map f lst =
    let rec go acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                go (f h :: acc) t
    in
    go [] lst

test "map" =
    assert ([1, 2, 3] |> map (\x -> x * 2) |> sum == 12)


-- | Apply a function to every element along with its index.
--
--     indexedMap (\i x -> i) ["a", "b", "c"] == [0, 1, 2]
--
export
indexedMap : (Int -> a -> b) -> [a] -> [b]
indexedMap f lst =
    let rec go i acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                go (i + 1) (f i h :: acc) t
    in
    go 0 [] lst

test "indexedMap" =
    assert ([10, 20, 30] |> indexedMap (\i x -> i) |> sum == 3)


-- | Keep only elements that satisfy the predicate.
--
--     filter (\x -> x > 2) [1, 2, 3, 4] == [3, 4]
--
export
filter : (a -> Bool) -> [a] -> [a]
filter pred lst =
    let rec go acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                go (if pred h then h :: acc else acc) t
    in
    go [] lst

test "filter" =
    assert ([1, 2, 3, 4, 5] |> filter (\x -> x > 2) |> length == 3)


-- | Map with a function returning Maybe, keeping only Just values.
--
--     filterMap (\x -> if x > 2 then Just (x * 10) else Nothing) [1, 2, 3, 4] == [30, 40]
--
export
filterMap : (a -> Maybe b) -> [a] -> [b]
filterMap f lst =
    let rec go acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                match f h
                    when Just v ->
                        go (v :: acc) t
                    when Nothing ->
                        go acc t
    in
    go [] lst

test "filterMap" =
    assert ([1, 2, 3, 4] |> filterMap (\x -> if x > 2 then Just (x * 10) else Nothing) == [30, 40])
    assert (filterMap (\x -> Nothing) [1, 2, 3] == [])


-- | Reverse a list.
--
--     reverse [1, 2, 3] == [3, 2, 1]
--
export
reverse : [a] -> [a]
reverse lst =
    reverseOnto [] lst

-- | Put the elements of a list in front of another one, the last one first.
reverseOnto acc lst =
    match lst
        when [] ->
            acc
        when [h|t] ->
            reverseOnto (h :: acc) t

test "reverse" =
    assert ([1, 2, 3] |> reverse |> head == Just 3)


-- # Combine


-- | Append two lists.
--
--     append [1, 2] [3, 4] == [1, 2, 3, 4]
--
export
append : [a] -> [a] -> [a]
append lst1 lst2 =
    reverseOnto lst2 (reverse lst1)

test "append" =
    assert (length (append [1, 2] [3, 4]) == 4)
    assert (sum (append [1, 2] [3, 4]) == 10)


-- | Flatten a list of lists.
--
--     concat [[1, 2], [3], [4, 5]] == [1, 2, 3, 4, 5]
--
export
concat : [[a]] -> [a]
concat lsts =
    foldr append [] lsts

test "concat" =
    assert ([[1, 2], [3], [4, 5]] |> concat |> sum == 15)


-- | Map then flatten.
--
--     flatMap (\x -> [x, x]) [1, 2, 3] == [1, 1, 2, 2, 3, 3]
--
export
flatMap : (a -> [b]) -> [a] -> [b]
flatMap f lst =
    map f lst |> concat

test "flatMap" =
    assert (flatMap (\x -> [x, x]) [1, 2, 3] == [1, 1, 2, 2, 3, 3])
    assert (flatMap (\x -> []) [1, 2, 3] == [])


-- | Pair up elements from two lists. Stops at the shorter list.
--
--     zip [1, 2, 3] ["a", "b"] == [(1, "a"), (2, "b")]
--
export
zip : [a] -> [b] -> [(a, b)]
zip lst1 lst2 =
    let rec go acc xs ys =
        match xs
            when [] ->
                reverse acc
            when [x|xrest] ->
                match ys
                    when [] ->
                        reverse acc
                    when [y|yrest] ->
                        go ((x, y) :: acc) xrest yrest
    in
    go [] lst1 lst2

test "zip" =
    let pairs = zip [1, 2, 3] [4, 5, 6]
    assert (length pairs == 3)
    assert (pairs |> foldl (\acc pair -> let (a, b) = pair in acc + a + b) 0 == 21)


-- | Combine two lists element-wise with a function.
--
--     zipWith (\a b -> a + b) [1, 2, 3] [10, 20, 30] == [11, 22, 33]
--
export
zipWith : (a -> b -> c) -> [a] -> [b] -> [c]
zipWith f lst1 lst2 =
    let rec go acc xs ys =
        match xs
            when [] ->
                reverse acc
            when [x|xrest] ->
                match ys
                    when [] ->
                        reverse acc
                    when [y|yrest] ->
                        go (f x y :: acc) xrest yrest
    in
    go [] lst1 lst2

test "zipWith" =
    assert (zipWith (\a b -> a + b) [1, 2, 3] [10, 20, 30] == [11, 22, 33])
    assert (zipWith (\a b -> a + b) [1, 2] [10] == [11])
    assert (zipWith (\a b -> a + b) [] [1, 2] == [])


-- | Split a list of pairs into a pair of lists.
--
--     unzip [(1, "a"), (2, "b")] == ([1, 2], ["a", "b"])
--
export
unzip : [(a, b)] -> ([a], [b])
unzip pairs =
    let rec go xs ys zs =
        match zs
            when [] ->
                (reverse xs, reverse ys)
            when [h|t] ->
                let (a, b) = h
                in go (a :: xs) (b :: ys) t
    in
    go [] [] pairs

test "unzip" =
    let (xs, ys) = [(1, "a"), (2, "b"), (3, "c")] |> unzip
    assert (xs == [1, 2, 3])
    assert (ys == ["a", "b", "c"])


-- | Put a separator between every element of a list.
--
--     intersperse 0 [1, 2, 3] == [1, 0, 2, 0, 3]
--
export
intersperse : a -> [a] -> [a]
intersperse sep lst =
    let rec go acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                go (h :: sep :: acc) t
    in
    match lst
        when [] ->
            []
        when [h|t] ->
            go [h] t

test "intersperse" =
    assert ([1, 2, 3] |> intersperse 0 |> sum == 6)
    assert ([1, 2, 3] |> intersperse 0 |> length == 5)


-- | Interleave two lists, alternating elements from each.
--
--     interleave [1, 2, 3] [10, 20] == [1, 10, 2, 20, 3]
--
export
interleave : [a] -> [a] -> [a]
interleave lst1 lst2 =
    let rec go acc xs ys =
        match xs
            when [] ->
                reverseOnto ys acc
            when [h|t] ->
                go (h :: acc) ys t
    in
    go [] lst1 lst2

test "interleave" =
    assert (interleave [1, 2, 3] [10, 20] == [1, 10, 2, 20, 3])
    assert (interleave [] [1, 2] == [1, 2])
    assert (interleave [1, 2] [] == [1, 2])
    assert (interleave [] [] == [])
    assert (interleave ["a", "b"] ["x"] == ["a", "x", "b"])


-- # Slice


-- | Take the first n elements of a list.
--
--     take 2 [1, 2, 3, 4] == [1, 2]
--
export
take : Int -> [a] -> [a]
take n lst =
    let rec go acc left xs =
        if left == 0 then
            reverse acc
        else
            match xs
                when [] ->
                    reverse acc
                when [h|t] ->
                    go (h :: acc) (left - 1) t
    in
    go [] n lst

test "take" =
    assert ([1, 2, 3, 4] |> take 2 |> sum == 3)


-- | Drop the first n elements of a list.
--
--     drop 2 [1, 2, 3, 4] == [3, 4]
--
export
drop : Int -> [a] -> [a]
drop n lst =
    if n == 0 then
        lst
    else
        match lst
            when [] ->
                []
            when [_|t] ->
                drop (n - 1) t

test "drop" =
    assert ([1, 2, 3, 4] |> drop 2 |> sum == 7)


-- | Take elements while predicate holds.
--
--     takeWhile (\x -> x < 3) [1, 2, 3, 4] == [1, 2]
--
export
takeWhile : (a -> Bool) -> [a] -> [a]
takeWhile pred lst =
    let (taken, _) = span pred lst
    in taken

test "takeWhile" =
    assert ([1, 2, 3, 4] |> takeWhile (\x -> x < 3) == [1, 2])
    assert (takeWhile (\x -> x < 0) [1, 2, 3] == [])


-- | Drop elements while predicate holds.
--
--     dropWhile (\x -> x < 3) [1, 2, 3, 4] == [3, 4]
--
export
dropWhile : (a -> Bool) -> [a] -> [a]
dropWhile pred lst =
    match lst
        when [] ->
            []
        when [h|t] ->
            if pred h then
                dropWhile pred t
            else
                lst

test "dropWhile" =
    assert ([1, 2, 3, 4] |> dropWhile (\x -> x < 3) == [3, 4])
    assert (dropWhile (\x -> x < 0) [1, 2, 3] == [1, 2, 3])


-- | Split a list at the point where the predicate stops holding.
--
--     span (\x -> x < 3) [1, 2, 3, 4] == ([1, 2], [3, 4])
--
export
span : (a -> Bool) -> [a] -> ([a], [a])
span pred lst =
    let rec go acc xs =
        match xs
            when [] ->
                (reverse acc, [])
            when [h|t] ->
                if pred h then
                    go (h :: acc) t
                else
                    (reverse acc, xs)
    in
    go [] lst

test "span" =
    let (a, b) = [1, 2, 3, 4] |> span (\x -> x < 3)
    assert (a == [1, 2])
    assert (b == [3, 4])


-- # Search


-- | Find the first element satisfying a predicate, or Nothing.
--
--     find (\x -> x > 2) [1, 2, 3, 4] == Just 3
--
export
find : (a -> Bool) -> [a] -> Maybe a
find pred lst =
    match lst
        when [] ->
            Nothing
        when [h|t] ->
            if pred h then
                Just h
            else
                find pred t

test "find" =
    assert ([1, 2, 3, 4] |> find (\x -> x > 2) == Just 3)
    assert (find (\x -> x > 10) [1, 2, 3] == Nothing)


-- | Split a list into elements that pass and fail a predicate.
--
--     partition (\x -> x > 2) [1, 2, 3, 4] == ([3, 4], [1, 2])
--
export
partition : (a -> Bool) -> [a] -> ([a], [a])
partition pred lst =
    let rec go yes no xs =
        match xs
            when [] ->
                (reverse yes, reverse no)
            when [h|t] ->
                if pred h then
                    go (h :: yes) no t
                else
                    go yes (h :: no) t
    in
    go [] [] lst

test "partition" =
    let (yes, no) = [1, 2, 3, 4] |> partition (\x -> x > 2)
    assert (sum yes == 7)
    assert (sum no == 3)


-- # Deduplicate


-- | Remove duplicate elements (O(n^2), uses ==).
--
--     unique [1, 2, 1, 3, 2] == [1, 2, 3]
--
export
unique : Eq a => [a] -> [a]
unique lst =
    let rec go acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                if acc |> any (\x -> x == h) then
                    go acc t
                else
                    go (h :: acc) t
    in
    go [] lst

test "unique" =
    assert ([1, 2, 1, 3, 2] |> unique == [1, 2, 3])
    assert (unique [] == [])
    assert ([1, 1, 1] |> unique == [1])


-- | Remove duplicates by a key function (O(n^2), uses == on keys).
-- Keeps the first element for each distinct key.
--
--     uniqueBy (\x -> x % 3) [1, 2, 3, 4, 5] == [1, 2, 3]
--
export
uniqueBy : Eq b => (a -> b) -> [a] -> [a]
uniqueBy f lst =
    let rec go seen acc xs =
        match xs
            when [] ->
                reverse acc
            when [h|t] ->
                let key = f h
                in if seen |> any (\k -> k == key) then
                    go seen acc t
                else
                    go (key :: seen) (h :: acc) t
    in
    go [] [] lst

test "uniqueBy" =
    assert (uniqueBy (\x -> x % 3) [1, 2, 3, 4, 5] == [1, 2, 3])
    assert (uniqueBy (\x -> x) [1, 2, 1] == [1, 2])
    assert (uniqueBy (\x -> 0) [1, 2, 3] == [1])


-- # Sort


export external sortWith : (a -> a -> Ordering) -> [a] -> [a]

test "sortWith" =
    assert ([5, 3, 1, 4, 2] |> sortWith (\a b -> compare a b) == [1, 2, 3, 4, 5])
    assert ([1, 2, 3] |> sortWith (\a b -> compare b a) == [3, 2, 1])


-- | Sort a list using the default compare function.
--
--     sort [3, 1, 2] == [1, 2, 3]
--
export
sort : Ord a => [a] -> [a]
sort lst =
    sortWith (\a b -> compare a b) lst

test "sort" =
    assert ([3, 1, 4, 1, 5] |> sort == [1, 1, 3, 4, 5])
    assert (sort [] == [])


-- | Sort a list by a derived key.
--
--     sortBy (\x -> 0 - x) [3, 1, 2] == [3, 2, 1]
--
export
sortBy : Ord b => (a -> b) -> [a] -> [a]
sortBy f lst =
    sortWith (\a b -> compare (f a) (f b)) lst

test "sortBy" =
    assert ([3, 1, 2] |> sortBy (\x -> 0 - x) == [3, 2, 1])
