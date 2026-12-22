-- Show, Eq, Ord, Encode and Decode without writing impls
--
-- Every type can be shown. It can also be compared, ordered, and written and read as JSON,
-- unless it contains a function or something from the host language. Nobody has to write or
-- ask for it.

import Std:Json (Encode, JStr, encodeString)
import Std:Json.Decode (Decode, DecodeError, andThen, decodeString, decoder, errorToString, fail, string, succeed)
import Std:List (foldl)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err, mapErr)
import Std:String (length, startsWith, substring)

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


-- ## JSON

test "write JSON" =
    assert (encodeString (Card { title = "Docs", column = Doing 2, due = Just 3 }) == "{\"title\": \"Docs\", \"column\": {\"$tag\": \"Doing\", \"0\": 2}, \"due\": 3}")
    assert (encodeString (1, true, ["a"]) == "[1, true, [\"a\"]]")

-- Type:decode reads what encodeString wrote. A field that is a Maybe can be missing
test "read JSON" =
    let card = Card { title = "Docs", column = Doing 2, due = Nothing }
    assert (Card:decode (encodeString card) == Ok card)
    assert (Card:decode "{\"column\": {\"$tag\": \"Todo\"}, \"new\": 1, \"title\": \"Docs\"}" == Ok (Card "Docs" Todo Nothing))

-- An error says where something is wrong
test "wrong JSON" =
    assert (cards "[{\"title\": 1}]" |> mapErr errorToString == Err "[0].title: expected a String")

-- decoder is the one for the type that is asked for. Here the signature says which one that is
cards : String -> Result [Card] DecodeError
cards text =
    decodeString decoder text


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


-- The same goes for JSON, where an impl can also check something
type Color = Hex String

impl Encode Color where
    encode color =
        match color
            when Hex digits ->
                JStr ("#" ++ digits)

impl Decode Color where
    decoder =
        string |> andThen \text ->
            if startsWith "#" text then
                succeed (Hex (dropFirst text))
            else
                fail "expected a color"

dropFirst text = substring 1 (length text) text

type Theme = { back : Color, front : Color }

test "JSON of your own" =
    let theme = Theme (Hex "fff") (Hex "000")
    assert (encodeString theme == "{\"back\": \"#fff\", \"front\": \"#000\"}")
    assert (Theme:decode "{\"back\": \"#fff\", \"front\": \"#000\"}" == Ok theme)
    assert (Theme:decode "{\"back\": \"red\"}" |> mapErr errorToString == Err "back: expected a color")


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
