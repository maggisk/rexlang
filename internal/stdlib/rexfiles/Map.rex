import Std:Maybe (Maybe, Just, Nothing)

export type Map k v = Empty | Node Int (Map k v) k v (Map k v)


-- # Internal AVL helpers


-- | Get the height of a map node (Empty = 0).
height m =
    match m
        when Empty ->
            0
        when Node h _ _ _ _ ->
            h


-- | Smart constructor -- computes height from children.
node l k v r =
    let
        lh = height l
        rh = height r
        h = if lh > rh then
                lh + 1
            else
                rh + 1
    in Node h l k v r


-- | Balance factor (left height minus right height).
balanceFactor m =
    match m
        when Empty ->
            0
        when Node _ l _ _ r ->
            height l - height r


-- | Rotate right around the root.
rotateRight m =
    match m
        when Node _ (Node _ a xk xv b) yk yv c ->
            node a xk xv (node b yk yv c)
        when _ ->
            m


-- | Rotate left around the root.
rotateLeft m =
    match m
        when Node _ a xk xv (Node _ b yk yv c) ->
            node (node a xk xv b) yk yv c
        when _ ->
            m


-- | Rebalance a node after insertion or removal.
rebalance m =
    match m
        when Empty ->
            Empty
        when Node _ l k v r ->
            let bf = height l - height r
            in if bf > 1 then
                if balanceFactor l < 0 then
                    rotateRight (node (rotateLeft l) k v r)
                else
                    rotateRight m
            else if bf < -1 then
                if balanceFactor r > 0 then
                    rotateLeft (node l k v (rotateRight r))
                else
                    rotateLeft m
            else
                m


-- # Query


-- | Count the number of entries in the map.
export
size : Map k v -> Int
size m =
    match m
        when Empty ->
            0
        when Node _ l _ _ r ->
            1 + size l + size r


-- | Check if the map is empty.
export
isEmpty : Map k v -> Bool
isEmpty m =
    match m
        when Empty ->
            true
        when _ ->
            false


-- | Look up a key, returning Just value or Nothing.
export
lookup : Ord k => k -> Map k v -> Maybe v
lookup key m =
    match m
        when Empty ->
            Nothing
        when Node _ l k v r ->
            match compare key k
                when LT ->
                    lookup key l
                when GT ->
                    lookup key r
                when EQ ->
                    Just v


-- | Check if a key is present in the map.
export
member : Ord k => k -> Map k v -> Bool
member key m =
    match m
        when Empty ->
            false
        when Node _ l k _ r ->
            match compare key k
                when LT ->
                    member key l
                when GT ->
                    member key r
                when EQ ->
                    true


-- # Create


-- | An empty map.
export
empty = Empty


-- | Create a map with a single key-value pair.
export
singleton : k -> v -> Map k v
singleton k v = Node 1 Empty k v Empty

test "empty and singleton" =
    assert (isEmpty empty)
    assert (singleton 1 10 |> isEmpty |> not)
    assert (size (singleton 1 10) == 1)


-- # Modify


-- | Insert a key-value pair, replacing any existing value for the key.
export
insert : Ord k => k -> v -> Map k v -> Map k v
insert key val m =
    match m
        when Empty ->
            Node 1 Empty key val Empty
        when Node h l k v r ->
            match compare key k
                when LT ->
                    rebalance (node (insert key val l) k v r)
                when GT ->
                    rebalance (node l k v (insert key val r))
                when EQ ->
                    Node h l key val r

test "insert" =
    let m = empty |> insert 1 10 |> insert 2 20
    assert (size m == 2)
    assert (m |> lookup 1 == Just 10)
    assert (m |> lookup 2 == Just 20)
    assert (member 1 m)
    assert (m |> member 3 |> not)

test "insert replaces existing key" =
    let m = empty |> insert 1 10 |> insert 1 99
    assert (size m == 1)
    assert (m |> lookup 1 == Just 99)


-- | Remove the minimum element, returning (minKey, minValue, remaining).
removeMin m =
    match m
        when Node _ (Empty) k v r ->
            (k, v, r)
        when Node _ l k v r ->
            let (mk, mv, newL) = removeMin l
            in (mk, mv, rebalance (node newL k v r))
        when Empty ->
            error "removeMin: empty map"


-- | Remove a key from the map.
export
remove : Ord k => k -> Map k v -> Map k v
remove key m =
    match m
        when Empty ->
            Empty
        when Node _ l k v r ->
            match compare key k
                when LT ->
                    rebalance (node (remove key l) k v r)
                when GT ->
                    rebalance (node l k v (remove key r))
                when EQ ->
                    match r
                        when Empty ->
                            l
                        when _ ->
                            let (mk, mv, newR) = removeMin r
                            in rebalance (node l mk mv newR)

test "remove" =
    let m = empty |> insert 1 10 |> insert 2 20 |> insert 3 30
    let m2 = remove 2 m
    assert (size m2 == 2)
    assert (member 1 m2)
    assert (m2 |> member 2 |> not)
    assert (member 3 m2)


-- | Update the value at a key by applying a function. If the key is not there, nothing changes. Use
-- upsert to add it then.
export
update : Ord k => k -> (v -> v) -> Map k v -> Map k v
update key f m =
    match m
        when Empty ->
            Empty
        when Node h l k v r ->
            match compare key k
                when LT ->
                    Node h (update key f l) k v r
                when GT ->
                    Node h l k v (update key f r)
                when EQ ->
                    Node h l k (f v) r

test "update" =
    let m = insert 1 10 empty
    let m2 = update 1 (\v -> v + 5) m
    assert (m2 |> lookup 1 == Just 15)
    assert (update 2 (\v -> v + 5) m == m)

-- | Update the value at a key by applying a function, or add the key with a first value if it is not there.
--
--     fromList [("a", 1)] |> upsert "a" 1 (\n -> n + 1) |> upsert "b" 1 (\n -> n + 1)
--         -- the same as fromList [("a", 2), ("b", 1)]
--
export
upsert : Ord k => k -> v -> (v -> v) -> Map k v -> Map k v
upsert key first f m =
    match lookup key m
        when Nothing ->
            insert key first m
        when Just v ->
            insert key (f v) m

test "upsert" =
    let m = empty |> upsert "a" 1 (\n -> n + 1) |> upsert "b" 1 (\n -> n + 1) |> upsert "a" 1 (\n -> n + 1)
    assert (toList m == [("a", 2), ("b", 1)])


-- | Build a map from a list of (key, value) pairs.
export
fromList : Ord k => [(k, v)] -> Map k v
fromList lst =
    let rec go acc pairs =
        match pairs
            when [] ->
                acc
            when [pair | rest] ->
                let (k, v) = pair
                in go (insert k v acc) rest
    in
    go empty lst

test "fromList" =
    let m = fromList [(1, 10), (2, 20), (3, 30)]
    assert (size m == 3)
    assert (m |> lookup 2 == Just 20)


-- # Fold


-- | Fold over key-value pairs from smallest to largest key.
export
foldl : (k -> v -> a -> a) -> a -> Map k v -> a
foldl f acc m =
    match m
        when Empty ->
            acc
        when Node _ l k v r ->
            let
                acc1 = foldl f acc l
                acc2 = f k v acc1
            in foldl f acc2 r

test "foldl" =
    let m = fromList [(1, 10), (2, 20), (3, 30)]
    assert (foldl (\k v acc -> acc + v) 0 m == 60)


-- | Fold over key-value pairs from largest to smallest key.
export
foldr : (k -> v -> a -> a) -> a -> Map k v -> a
foldr f acc m =
    match m
        when Empty ->
            acc
        when Node _ l k v r ->
            let
                acc1 = foldr f acc r
                acc2 = f k v acc1
            in foldr f acc2 l


-- # Convert


-- | Convert to a sorted list of (key, value) pairs.
export
toList : Map k v -> [(k, v)]
toList m =
    foldr (\k v acc -> (k, v) :: acc) [] m


-- | Get all keys in sorted order.
export
keys : Map k v -> [k]
keys m =
    foldr (\k v acc -> k :: acc) [] m


-- | Get all values in key order.
export
values : Map k v -> [v]
values m =
    foldr (\k v acc -> v :: acc) [] m

test "keys and values" =
    import Std:List (length)
    let m = fromList [(3, 30), (1, 10), (2, 20)]
    assert (length (keys m) == 3)
    assert (length (values m) == 3)


-- # Transform


-- | Apply a function to every value in the map.
export
map : (v -> w) -> Map k v -> Map k w
map f m =
    match m
        when Empty ->
            Empty
        when Node h l k v r ->
            Node h (map f l) k (f v) (map f r)

test "map" =
    let m = fromList [(1, 10), (2, 20)]
    let m2 = map (\v -> v * 2) m
    assert (m2 |> lookup 1 == Just 20)
    assert (m2 |> lookup 2 == Just 40)


-- | Apply a function to every key-value pair in the map.
--
--     mapWithKey (\k v -> k + v) (fromList [(1, 10), (2, 20)]) == fromList [(1, 11), (2, 22)]
--
export
mapWithKey : (k -> v -> w) -> Map k v -> Map k w
mapWithKey f m =
    match m
        when Empty ->
            Empty
        when Node h l k v r ->
            Node h (mapWithKey f l) k (f k v) (mapWithKey f r)

test "mapWithKey" =
    let m = fromList [(1, 10), (2, 20)]
    let m2 = mapWithKey (\k v -> k + v) m
    assert (m2 |> lookup 1 == Just 11)
    assert (m2 |> lookup 2 == Just 22)


-- | Keep only entries where the predicate returns true.
export
filter : Ord k => (k -> v -> Bool) -> Map k v -> Map k v
filter pred m =
    foldl (\k v acc ->
        if pred k v then
            insert k v acc
        else
            acc) empty m

test "filter" =
    let m = fromList [(1, 10), (2, 20), (3, 30)]
    let m2 = filter (\k v -> v > 15) m
    assert (size m2 == 2)
    assert (m2 |> member 1 |> not)
    assert (member 2 m2)


-- # Set operations


-- | Left-biased merge of two maps (m1 wins on key collision).
--
--     union (fromList [(1, 10)]) (fromList [(1, 99), (2, 20)]) == fromList [(1, 10), (2, 20)]
--
export
union : Ord k => Map k v -> Map k v -> Map k v
union m1 m2 =
    foldl (\k v acc -> insert k v acc) m2 m1

test "union" =
    let m1 = fromList [(1, 10), (2, 20)]
    let m2 = fromList [(2, 99), (3, 30)]
    let m3 = union m1 m2
    assert (size m3 == 3)
    assert (m3 |> lookup 1 == Just 10)
    assert (m3 |> lookup 2 == Just 20)
    assert (m3 |> lookup 3 == Just 30)


-- | Merge two maps with a conflict resolver.
--
--     unionWith (\a b -> a + b) (fromList [(1, 10)]) (fromList [(1, 20), (2, 30)])
--
export
unionWith : Ord k => (v -> v -> v) -> Map k v -> Map k v -> Map k v
unionWith f m1 m2 =
    foldl (\k v acc ->
        match lookup k acc
            when Just existing ->
                insert k (f v existing) acc
            when Nothing ->
                insert k v acc) m2 m1

test "unionWith" =
    let m1 = fromList [(1, 10), (2, 20)]
    let m2 = fromList [(2, 30), (3, 40)]
    let m3 = unionWith (\a b -> a + b) m1 m2
    assert (size m3 == 3)
    assert (m3 |> lookup 2 == Just 50)


-- | Keep only keys present in both maps (values from m1).
--
--     intersect (fromList [(1, 10), (2, 20)]) (fromList [(2, 99), (3, 30)]) == fromList [(2, 20)]
--
export
intersect : Ord k => Map k v -> Map k v -> Map k v
intersect m1 m2 =
    filter (\k v -> member k m2) m1

test "intersect" =
    let m1 = fromList [(1, 10), (2, 20), (3, 30)]
    let m2 = fromList [(2, 99), (3, 88)]
    let m3 = intersect m1 m2
    assert (size m3 == 2)
    assert (m3 |> lookup 2 == Just 20)
    assert (m3 |> member 1 |> not)


-- | Intersect with a value combiner.
--
--     intersectWith (\a b -> a + b) (fromList [(1, 10), (2, 20)]) (fromList [(2, 30), (3, 40)])
--
export
intersectWith : Ord k => (v -> v -> v) -> Map k v -> Map k v -> Map k v
intersectWith f m1 m2 =
    foldl (\k v acc ->
        match lookup k m2
            when Just v2 ->
                insert k (f v v2) acc
            when Nothing ->
                acc) empty m1

test "intersectWith" =
    let m1 = fromList [(1, 10), (2, 20)]
    let m2 = fromList [(2, 30), (3, 40)]
    let m3 = intersectWith (\a b -> a + b) m1 m2
    assert (size m3 == 1)
    assert (m3 |> lookup 2 == Just 50)


-- | Keys in m1 but not in m2.
--
--     difference (fromList [(1, 10), (2, 20), (3, 30)]) (fromList [(2, 99)]) == fromList [(1, 10), (3, 30)]
--
export
difference : Ord k => Map k v -> Map k v -> Map k v
difference m1 m2 =
    filter (\k v -> not (member k m2)) m1

test "difference" =
    let m1 = fromList [(1, 10), (2, 20), (3, 30)]
    let m2 = fromList [(2, 99)]
    let m3 = difference m1 m2
    assert (size m3 == 2)
    assert (member 1 m3)
    assert (m3 |> member 2 |> not)
    assert (member 3 m3)


-- # Min/Max


-- | Return the smallest key-value pair, or Nothing for empty maps.
--
--     findMin (fromList [(3, 30), (1, 10), (2, 20)]) == Just (1, 10)
--
export
findMin : Map k v -> Maybe (k, v)
findMin m =
    match m
        when Empty ->
            Nothing
        when Node _ (Empty) k v _ ->
            Just (k, v)
        when Node _ l _ _ _ ->
            findMin l


-- | Return the largest key-value pair, or Nothing for empty maps.
--
--     findMax (fromList [(3, 30), (1, 10), (2, 20)]) == Just (3, 30)
--
export
findMax : Map k v -> Maybe (k, v)
findMax m =
    match m
        when Empty ->
            Nothing
        when Node _ _ k v (Empty) ->
            Just (k, v)
        when Node _ _ _ _ r ->
            findMax r

test "findMin and findMax" =
    let m = fromList [(3, 30), (1, 10), (2, 20)]
    assert (findMin m == Just (1, 10))
    assert (findMax m == Just (3, 30))
    assert (findMin empty == Nothing)
    assert (findMax empty == Nothing)


-- # Instances


-- What counts is what is in a map. The same entries can make different trees.

impl Show (Map k v) where
    show m =
        "Map ${toList m}"

impl Eq (Map k v) where
    eq m1 m2 =
        size m1 == size m2 && eq (toList m1) (toList m2)

impl Ord (Map k v) where
    compare m1 m2 =
        compare (toList m1) (toList m2)

test "instances" =
    let ab = fromList [(1, "a"), (2, "b")]
    let ba = fromList [(2, "b"), (1, "a")]
    assert (show ab == "Map [(1, a), (2, b)]")
    assert (eq ab ba)
    assert (eq ab (remove 1 ab) |> not)
    assert (compare ab ba == EQ)
    assert (compare (remove 2 ab) ab == LT)


-- # Predicates


-- | Check if any key-value pair satisfies the predicate.
--
--     any (\k v -> v > 20) (fromList [(1, 10), (2, 30)]) == true
--
export
any : (k -> v -> Bool) -> Map k v -> Bool
any pred m =
    foldl (\k v acc -> acc || pred k v) false m


-- | Check if all key-value pairs satisfy the predicate.
--
--     all (\k v -> v > 0) (fromList [(1, 10), (2, 20)]) == true
--
export
all : (k -> v -> Bool) -> Map k v -> Bool
all pred m =
    foldl (\k v acc -> acc && pred k v) true m

test "any and all" =
    let m = fromList [(1, 10), (2, 30)]
    assert (any (\k v -> v > 20) m)
    assert (m |> any (\k v -> v > 100) |> not)
    assert (all (\k v -> v > 0) m)
    assert (m |> all (\k v -> v > 20) |> not)
