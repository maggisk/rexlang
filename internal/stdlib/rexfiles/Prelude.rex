-- # Prelude — loaded automatically before user code


-- ## Ordering type

export type Ordering = LT | EQ | GT


-- ## Eq trait

export trait Eq a where
    eq : a -> a -> Bool

impl Eq Int where
    eq x y = x == y

impl Eq Float where
    eq x y = x == y

impl Eq String where
    eq x y = x == y

impl Eq Bool where
    eq x y = x == y


-- ## Ord trait

export trait Ord a where
    compare : a -> a -> Ordering

impl Ord Int where
    compare x y =
        if x < y then
            LT
        else if x == y then
            EQ
        else
            GT

impl Ord Float where
    compare x y =
        if x < y then
            LT
        else if x == y then
            EQ
        else
            GT

impl Ord String where
    compare x y =
        if x < y then
            LT
        else if x == y then
            EQ
        else
            GT

impl Ord Bool where
    compare x y =
        if x < y then
            LT
        else if x == y then
            EQ
        else
            GT


-- ## Show trait

export trait Show a where
    show : a -> String

impl Show Int where
    show n = showInt n

impl Show Float where
    show n = showFloat n

impl Show Bool where
    show b =
        if b then
            "true"
        else
            "false"

impl Show String where
    show s = s


-- ## Instances for ()

impl Show () where
    show _ = "()"

impl Eq () where
    eq _ _ = true

impl Ord () where
    compare _ _ = EQ


-- ## Instances for lists

impl Show (List a) where
    show xs =
        let rec texts acc items =
            match items
                when [] ->
                    acc
                when [h|t] ->
                    texts (show h :: acc) t
        in "[" ++ joinReversed (texts [] xs) ++ "]"

-- | Join texts with ", ", the last one first. This joins neighbours until there is only one
-- text. Adding one after the other would copy all that is there already each time.
joinReversed texts =
    match texts
        when [] ->
            ""
        when [text] ->
            text
        when _ ->
            joinInOrder (joinPairs (\later earlier -> earlier ++ ", " ++ later) [] texts)

joinInOrder texts =
    match texts
        when [text] ->
            text
        when _ ->
            joinReversed (joinPairs (\earlier later -> earlier ++ ", " ++ later) [] texts)

-- | The result is the other way round.
joinPairs join acc texts =
    match texts
        when [] ->
            acc
        when [text] ->
            text :: acc
        when [a|[b|rest]] ->
            joinPairs join (join a b :: acc) rest

impl Eq (List a) where
    eq xs ys =
        match (xs, ys)
            when ([], []) ->
                true
            when ([x|xrest], [y|yrest]) ->
                eq x y && eq xrest yrest
            when _ ->
                false

impl Ord (List a) where
    compare xs ys =
        match (xs, ys)
            when ([], []) ->
                EQ
            when ([], _) ->
                LT
            when (_, []) ->
                GT
            when ([x|xrest], [y|yrest]) ->
                match compare x y
                    when EQ ->
                        compare xrest yrest
                    when result ->
                        result


-- ## Instances for tuples, up to six values

impl Show (a, b) where
    show tuple =
        let (a, b) = tuple
        in "(" ++ show a ++ ", " ++ show b ++ ")"

impl Eq (a, b) where
    eq tuple1 tuple2 =
        let
            (a, b) = tuple1
            (u, v) = tuple2
        in eq a u && eq b v

impl Ord (a, b) where
    compare tuple1 tuple2 =
        let
            (a, b) = tuple1
            (u, v) = tuple2
        in
        match compare a u
            when EQ ->
                compare b v
            when result ->
                result

impl Show (a, b, c) where
    show tuple =
        let (a, b, c) = tuple
        in "(" ++ show a ++ ", " ++ show b ++ ", " ++ show c ++ ")"

impl Eq (a, b, c) where
    eq tuple1 tuple2 =
        let
            (a, b, c) = tuple1
            (u, v, w) = tuple2
        in eq a u && eq b v && eq c w

impl Ord (a, b, c) where
    compare tuple1 tuple2 =
        let
            (a, b, c) = tuple1
            (u, v, w) = tuple2
        in
        match compare a u
            when EQ ->
                match compare b v
                    when EQ ->
                        compare c w
                    when result ->
                        result
            when result ->
                result

impl Show (a, b, c, d) where
    show tuple =
        let (a, b, c, d) = tuple
        in "(" ++ show a ++ ", " ++ show b ++ ", " ++ show c ++ ", " ++ show d ++ ")"

impl Eq (a, b, c, d) where
    eq tuple1 tuple2 =
        let
            (a, b, c, d) = tuple1
            (u, v, w, x) = tuple2
        in eq a u && eq b v && eq c w && eq d x

impl Ord (a, b, c, d) where
    compare tuple1 tuple2 =
        let
            (a, b, c, d) = tuple1
            (u, v, w, x) = tuple2
        in
        match compare a u
            when EQ ->
                match compare b v
                    when EQ ->
                        match compare c w
                            when EQ ->
                                compare d x
                            when result ->
                                result
                    when result ->
                        result
            when result ->
                result

impl Show (a, b, c, d, e) where
    show tuple =
        let (a, b, c, d, e) = tuple
        in "(" ++ show a ++ ", " ++ show b ++ ", " ++ show c ++ ", " ++ show d ++ ", " ++ show e ++ ")"

impl Eq (a, b, c, d, e) where
    eq tuple1 tuple2 =
        let
            (a, b, c, d, e) = tuple1
            (u, v, w, x, y) = tuple2
        in eq a u && eq b v && eq c w && eq d x && eq e y

impl Ord (a, b, c, d, e) where
    compare tuple1 tuple2 =
        let
            (a, b, c, d, e) = tuple1
            (u, v, w, x, y) = tuple2
        in
        match compare a u
            when EQ ->
                match compare b v
                    when EQ ->
                        match compare c w
                            when EQ ->
                                match compare d x
                                    when EQ ->
                                        compare e y
                                    when result ->
                                        result
                            when result ->
                                result
                    when result ->
                        result
            when result ->
                result

impl Show (a, b, c, d, e, f) where
    show tuple =
        let (a, b, c, d, e, f) = tuple
        in "(" ++ show a ++ ", " ++ show b ++ ", " ++ show c ++ ", " ++ show d ++ ", " ++ show e ++ ", " ++ show f ++ ")"

impl Eq (a, b, c, d, e, f) where
    eq tuple1 tuple2 =
        let
            (a, b, c, d, e, f) = tuple1
            (u, v, w, x, y, z) = tuple2
        in eq a u && eq b v && eq c w && eq d x && eq e y && eq f z

impl Ord (a, b, c, d, e, f) where
    compare tuple1 tuple2 =
        let
            (a, b, c, d, e, f) = tuple1
            (u, v, w, x, y, z) = tuple2
        in
        match compare a u
            when EQ ->
                match compare b v
                    when EQ ->
                        match compare c w
                            when EQ ->
                                match compare d x
                                    when EQ ->
                                        match compare e y
                                            when EQ ->
                                                compare f z
                                            when result ->
                                                result
                                    when result ->
                                        result
                            when result ->
                                result
                    when result ->
                        result
            when result ->
                result
