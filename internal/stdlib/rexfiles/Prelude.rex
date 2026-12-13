-- # Prelude — loaded automatically before user code


-- ## Ordering type

export type Ordering = LT | EQ | GT


-- ## Eq trait

-- x == y is eq x y, and x != y is the opposite. Every type has an impl that compares what is in
-- its values, unless there is something in them that cannot be compared. The operators compare
-- Int, Float, String and Bool themselves, which is what their impls here use.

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

-- x < y means that compare x y is LT, x <= y that it is not GT, and so on. Every type that can
-- have one has an impl: constructors come in the order in which they are declared, and what is in
-- a value counts from left to right. The operators compare Int, Float and String themselves.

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

-- | NaN is equal to itself here and comes after all other numbers, so that sorting and Std:Map
-- work with it. Between two Floats the operators say something else: x < y, x > y, x <= y, x >= y
-- and x == y are all false if one of them is NaN. Where they use compare, because a function is
-- for any type or a Float is in another value, they say what it says. -0.0 and 0.0 are equal.
impl Ord Float where
    compare x y =
        if x < y then
            LT
        else if x > y then
            GT
        else if x == y then
            EQ
        else if x == x then
            LT
        else if y == y then
            GT
        else
            EQ

impl Ord String where
    compare x y =
        if x < y then
            LT
        else if x == y then
            EQ
        else
            GT

-- | false comes before true.
impl Ord Bool where
    compare x y =
        if x == y then
            EQ
        else if x then
            GT
        else
            LT


-- ## Show trait

-- "${x}", print and println use show. Every type that is declared has an impl, and so do tuples.
-- Functions have none. So show (Box f) is an error for type Box a = Box a, as it is for show f.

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
        in "[${joinReversed ", " (texts [] xs)}]"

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
        match xs
            when [x|xrest] ->
                match ys
                    when [y|yrest] ->
                        x == y && eq xrest yrest
                    when _ ->
                        false
            when _ ->
                match ys
                    when [] ->
                        true
                    when _ ->
                        false

-- | The first difference decides, and a list comes before longer ones that start like it.
impl Ord (List a) where
    compare xs ys =
        match xs
            when [x|xrest] ->
                match ys
                    when [y|yrest] ->
                        match compare x y
                            when EQ ->
                                compare xrest yrest
                            when result ->
                                result
                    when _ ->
                        GT
            when _ ->
                match ys
                    when [] ->
                        EQ
                    when _ ->
                        LT
