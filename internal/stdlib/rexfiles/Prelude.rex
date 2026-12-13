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
        in "[" ++ joinReversed ", " (texts [] xs) ++ "]"

-- | Join texts with something between them, the last one first. This joins neighbours until
-- there is only one text. Adding one after the other would copy all that is there already each
-- time. Derived impls of Show use this too.
joinReversed between texts =
    match texts
        when [] ->
            ""
        when [text] ->
            text
        when _ ->
            joinInOrder between (joinPairs (\later earlier -> earlier ++ between ++ later) [] texts)

joinInOrder between texts =
    match texts
        when [text] ->
            text
        when _ ->
            joinReversed between (joinPairs (\earlier later -> earlier ++ between ++ later) [] texts)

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
