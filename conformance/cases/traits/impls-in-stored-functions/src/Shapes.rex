import Std:Maybe (Maybe, Just, Nothing)

-- | A value together with what can be done with it, so that others do not need the impl.
export type Item a = { value : a, text : a -> String, same : a -> a -> Bool }

export
item : (Show a, Eq a) => a -> Item a
item x = Item { value = x, text = show, same = eq }

export
itemOf : (Show a, Eq a) => [a] -> Item [a]
itemOf xs = Item { value = xs, text = \ys -> show ys ++ "!", same = \a b -> eq a b }

export
describe : Item a -> String
describe i =
    let
        text = i.text
        same = i.same
    in text i.value ++ (if same i.value i.value then " same" else " other")

-- | A function that keeps its impl for later.
export
later : Show a => a -> () -> String
later x = \_ -> show (x, [x])

export
counter : Show a => Int -> Maybe (a -> String)
counter n =
    if n > 0 then
        Just (\x -> "${n} " ++ show x)
    else
        Nothing
