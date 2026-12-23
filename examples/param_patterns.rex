-- Patterns as parameters: a function can take its arguments apart where it names them

import Std:List (map, foldl, sortBy)

-- A tuple
distance : (Int, Int) -> (Int, Int) -> Int
distance (x1, y1) (x2, y2) = size (x2 - x1) + size (y2 - y1)

size n = if n < 0 then -n else n

-- A record, with only the fields that matter, also inside of each other
type Address = { street : String, city : String }

type Person = { name : String, home : Address }

label : Person -> String
label (Person { name = n, home = Address { city = c } }) = "${n}, ${c}"

-- A constructor, if the type has only one
type Money = Cents Int

add : Money -> Money -> Money
add (Cents a) (Cents b) = Cents (a + b)

-- () makes a function of something that would be a constant
greeting () = "hello"

-- A parameter has to match every value. If there are several cases, give it a name and use `match`
describe order =
    match order
        when [] ->
            "nothing"
        when [(name, amount)|_] ->
            "${amount} ${name} first"

test "definitions" =
    assert distance (1, 1) (4, -3) == 7
    assert label (Person "Ann" (Address "Main Street 1" "Oslo")) == "Ann, Oslo"
    assert add (Cents 150) (Cents 50) == Cents 200
    assert greeting () == "hello"
    assert describe [("tea", 2), ("milk", 1)] == "2 tea first"

test "lambdas" =
    let prices = [("tea", 3), ("milk", 2)]
    assert (prices |> map (\(name, price) -> "${name}: ${price}")) == ["tea: 3", "milk: 2"]
    assert foldl (\sum (_, price) -> sum + price) 0 prices == 5
    assert (prices |> sortBy (\(_, price) -> price)) == [("milk", 2), ("tea", 3)]

test "in a let" =
    let swap (a, b) = (b, a)
    let rec count (n, sum) = if n == 0 then sum else count (n - 1, sum + n)
    assert swap (1, "a") == ("a", 1)
    assert count (4, 0) == 10

test "some of the arguments" =
    let from = distance (0, 0)
    assert ([(1, 2), (3, 4)] |> map from) == [3, 7]
