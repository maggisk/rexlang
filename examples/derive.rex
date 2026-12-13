-- Show, Eq and Ord without writing impls
--
-- Every type can be shown, and compared and ordered unless it contains a function or
-- something from the host language. Nobody has to write or ask for it.

import Std:List (foldl)
import Std:Maybe (Maybe, Just, Nothing)

type Column = Todo | Doing Int | Done

type Card = { title : String, column : Column, due : Maybe Int }

type Tree a = Leaf | Node (Tree a) a (Tree a)

test "show" =
    assert (show (Doing 2) == "Doing 2")
    assert ("${Card { title = "Docs", column = Todo, due = Just 3 }}" == "Card { title = Docs, column = Todo, due = Just 3 }")
    assert ("${Node Leaf 1 Leaf} ${[Todo, Done]}" == "Node Leaf 1 Leaf [Todo, Done]")

test "compare" =
    assert (Card "Docs" Done Nothing == Card "Docs" Done Nothing)
    assert (Card "Docs" Done Nothing != Card "Docs" Todo Nothing)
    assert (Node Leaf [1, 2] Leaf == Node Leaf [1, 2] Leaf)

-- Constructors come in the order in which they are declared, then what is in them
test "order" =
    assert (Todo < Doing 1 && Doing 1 < Doing 2 && Doing 2 < Done)
    assert (compare (Card "A" Done Nothing) (Card "B" Todo Nothing) == LT)
    assert (largest Todo [Doing 3, Done, Doing 1] == Done)


-- ## For any type

-- The signature says what callers have to bring: a type that has an order
largest : Ord a => a -> [a] -> a
largest first others =
    foldl (\best x -> if x > best then x else best) first others

-- Without a signature, the type says it too: Show a => String -> a -> String
labelled label x =
    "${label}: ${x}"

test "for any type" =
    assert (largest "b" ["a", "c"] == "c")
    assert (labelled "next" (Doing 1) == "next: Doing 1")


-- ## Impls of your own

-- An impl of your own takes the place of the derived one, also inside of other types. It has to
-- be in the module of the type
type Money = Cents Int

impl Show Money where
    show money =
        match money
            when Cents n ->
                "${n / 100}.${n / 10 % 10}${n % 10} EUR"

type Offer = { name : String, price : Money }

test "an impl of your own" =
    assert ("${Cents 250}" == "2.50 EUR")
    assert (show [Offer "Tea" (Cents 199)] == "[Offer { name = Tea, price = 1.99 EUR }]")


-- ## Functions

-- A function in a value can be shown, but not compared. So next == next is an error:
--
--     Step has no Eq, because its field run is a function. Write an impl of Eq for Step,
--     or compare something else
type Step = { name : String, run : Int -> Int }

test "functions" =
    let next = Step { name = "next", run = \n -> n + 1 }
    assert (show next == "Step { name = next, run = <function> }")
    assert (next.run 1 == 2)
