-- Set — values without an order of their own and without duplicates. It keeps them sorted, so all of its lists are.

import Std:Json (Encode, encode, encodeString)
import Std:Json.Decode as Decode
import Std:List as List
import Std:Map as Map
import Std:Map (Map)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Ok)

export opaque type Set a = Set (Map a ())


-- # Create


-- | A set without elements.
export
empty : Set a
empty = Set Map.empty


-- | A set with one element.
export
singleton : a -> Set a
singleton x =
    Set (Map.singleton x ())


-- | The elements of a list. Of those that are equal, one stays.
--
--     fromList [3, 1, 3] |> toList == [1, 3]
--
export
fromList : Ord a => [a] -> Set a
fromList list =
    List.foldl (\set x -> insert x set) empty list

test "empty, singleton and fromList" =
    assert (toList (singleton 1) == [1])
    assert (toList (fromList [3, 1, 3]) == [1, 3])
    assert (fromList [] != singleton 1)
    assert (remove 1 (singleton 1) == empty)


-- # Query


-- | The number of elements.
export
size : Set a -> Int
size (Set m) =
    Map.size m


export
isEmpty : Set a -> Bool
isEmpty (Set m) =
    Map.isEmpty m

test "size and isEmpty" =
    assert (size (fromList ["b", "a", "b"]) == 2)
    assert (isEmpty (fromList [1]) |> not)
    assert (isEmpty (fromList [1] |> remove 1))


-- | Is this an element of the set?
--
--     fromList [1, 2] |> member 2 == true
--
export
member : Ord a => a -> Set a -> Bool
member x (Set m) =
    Map.member x m

test "member" =
    let set = fromList [(1, "a"), (2, "b")]
    assert (member (2, "b") set)
    assert (member (2, "a") set |> not)


-- | Is every element of the first set in the second one too?
--
--     isSubset (fromList [1]) (fromList [1, 2]) == true
--
export
isSubset : Ord a => Set a -> Set a -> Bool
isSubset a b =
    size a <= size b && all (\x -> member x b) a


-- | The smallest element, or Nothing if there is none.
export
findMin : Set a -> Maybe a
findMin (Set m) =
    match Map.findMin m
        when Just (x, _) ->
            Just x
        when Nothing ->
            Nothing


-- | The largest element, or Nothing if there is none.
export
findMax : Set a -> Maybe a
findMax (Set m) =
    match Map.findMax m
        when Just (x, _) ->
            Just x
        when Nothing ->
            Nothing

test "findMin and findMax" =
    assert (findMin (fromList [2, 3, 1]) == Just 1)
    assert (findMax (fromList [2, 3, 1]) == Just 3)
    assert (findMin (fromList [1] |> remove 1) == Nothing)
    assert (findMax (fromList [1] |> remove 1) == Nothing)


-- | Is there an element for which the function gives true?
export
any : (a -> Bool) -> Set a -> Bool
any f (Set m) =
    Map.any (\x _ -> f x) m


-- | Does the function give true for every element?
export
all : (a -> Bool) -> Set a -> Bool
all f (Set m) =
    Map.all (\x _ -> f x) m

test "any and all" =
    let set = fromList [1, 2, 3]
    assert (any (\n -> n > 2) set)
    assert (any (\n -> n > 3) set |> not)
    assert (all (\n -> n > 0) set)
    assert (all (\n -> n > 1) set |> not)


-- # Change


-- | Add an element. If the set has it already, nothing changes.
export
insert : Ord a => a -> Set a -> Set a
insert x (Set m) =
    Set (Map.insert x () m)


-- | Take an element away. If the set does not have it, nothing changes.
export
remove : Ord a => a -> Set a -> Set a
remove x (Set m) =
    Set (Map.remove x m)

test "insert and remove" =
    let set = empty |> insert 2 |> insert 1 |> insert 2
    assert (toList set == [1, 2])
    assert (toList (remove 2 set) == [1])
    assert (remove 3 set == set)


-- | The elements for which the function gives true.
export
filter : Ord a => (a -> Bool) -> Set a -> Set a
filter f (Set m) =
    Set (Map.filter (\x _ -> f x) m)


-- | The elements for which the function gives true, and the others.
export
partition : Ord a => (a -> Bool) -> Set a -> (Set a, Set a)
partition f set =
    foldl (\(yes, no) x ->
        if f x then
            (insert x yes, no)
        else
            (yes, insert x no)) (empty, empty) set

test "filter and partition" =
    let set = fromList [1, 2, 3, 4]
    let isEven n = n % 2 == 0
    assert (filter isEven set == fromList [2, 4])
    assert (partition isEven set == (fromList [2, 4], fromList [1, 3]))


-- | What a function makes of the elements. It can be fewer, because some can become equal.
--
--     fromList [-1, 1, 2] |> map (\n -> n * n) == fromList [1, 4]
--
export
map : Ord b => (a -> b) -> Set a -> Set b
map f set =
    foldl (\acc x -> insert (f x) acc) empty set

test "map" =
    assert (map (\n -> n * n) (fromList [-1, 1, 2]) == fromList [1, 4])
    assert (map (\n -> "${n}") (fromList [9, 10]) |> toList == ["10", "9"])


-- # Two sets


-- | What is in one of the sets, or in both.
export
union : Ord a => Set a -> Set a -> Set a
union (Set a) (Set b) =
    Set (Map.union a b)


-- | What is in both sets.
export
intersect : Ord a => Set a -> Set a -> Set a
intersect (Set a) (Set b) =
    Set (Map.intersect a b)


-- | What is in the first set and not in the second one.
export
difference : Ord a => Set a -> Set a -> Set a
difference (Set a) (Set b) =
    Set (Map.difference a b)

test "two sets" =
    let a = fromList [1, 2, 3]
    let b = fromList [3, 4]
    assert (union a b == fromList [1, 2, 3, 4])
    assert (intersect a b == fromList [3])
    assert (difference a b == fromList [1, 2])
    assert (isSubset (fromList [1, 3]) a)
    assert (isSubset b a |> not)

test "all pairs of small sets are like lists" =
    let numbers = List.range 0 5
    let parts = List.foldl (\made n -> List.append made (List.map (\part -> n :: part) made)) [[]] numbers
    let isIn list n = List.any (\m -> m == n) list
    let fits a b =
            let
                first = fromList a
                second = fromList b
                those f = List.filter f numbers
            in toList (union first second) == those (\n -> isIn a n || isIn b n)
                && toList (intersect first second) == those (\n -> isIn a n && isIn b n)
                && toList (difference first second) == those (\n -> isIn a n && not (isIn b n))
                && isSubset first second == List.all (isIn b) a
                && (first == second) == (List.sort a == List.sort b)
                && size first == List.length a
    assert (List.length parts == 32)
    assert (List.all (\a -> List.all (fits a) parts) parts)


-- # Convert and fold


-- | All elements, from the smallest to the largest.
export
toList : Set a -> [a]
toList (Set m) =
    Map.keys m


-- | Go through the elements from the smallest to the largest. The function is one as for a list.
--
--     fromList [1, 2, 3] |> foldl (\sum n -> sum + n) 0 == 6
--
export
foldl : (b -> a -> b) -> b -> Set a -> b
foldl f start (Set m) =
    Map.foldl (\x _ acc -> f acc x) start m


-- | Go through the elements from the largest to the smallest.
export
foldr : (a -> b -> b) -> b -> Set a -> b
foldr f start (Set m) =
    Map.foldr (\x _ acc -> f x acc) start m

test "folds" =
    let set = fromList ["b", "c", "a"]
    assert (foldl (\acc x -> acc ++ x) "" set == "abc")
    assert (foldr (\x acc -> acc ++ x) "" set == "cba")


-- # Instances


-- What counts is what is in a set. The same elements can make different trees.

impl Show (Set a) where
    show set =
        "Set ${toList set}"

impl Eq (Set a) where
    eq a b =
        size a == size b && toList a == toList b

impl Ord (Set a) where
    compare a b =
        compare (toList a) (toList b)

-- | As JSON, a set is an array. One that comes in can have any order, and elements twice.
impl Encode (Set a) where
    encode set =
        encode (toList set)

impl Decode.Decode (Set a) where
    decoder =
        Decode.map fromList Decode.decoder

test "instances" =
    let ab = fromList ["a", "b"]
    assert ("${ab}" == "Set [a, b]")
    assert (ab == fromList ["b", "a"])
    assert (ab != fromList ["a", "c"])
    assert (compare ab (fromList ["a", "c"]) == LT)
    assert (map toList (fromList [ab, fromList ["b", "a"]]) == fromList [["a", "b"]])

test "JSON" =
    assert (encodeString (fromList [2, 1]) == "[1, 2]")
    assert (Decode.decodeString Decode.decoder "[2, 1, 2]" == Ok (fromList [1, 2]))
