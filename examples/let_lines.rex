-- Lines of a let that only do something, and `<-` for Result and Maybe

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err, mapErr)
import Std:String (parseInt)

type Problem = Missing String | NotANumber String

-- What a program was told, as in ["--port", "8080"]
setting : String -> [String] -> Result String Problem
setting name args =
    match args
        when [key, value|rest] ->
            if key == name then
                Ok value
            else
                setting name rest
        when _ ->
            Err (Missing name)

number : String -> Result Int Problem
number text =
    match parseInt text
        when Just n ->
            Ok n
        when Nothing ->
            Err (NotANumber text)

-- Each `<-` takes the value out of an Ok. An Err ends the let, and is what it gives
address : [String] -> Result String Problem
address args =
    let
        println "reading ${args}"
        host <- setting "--host" args
        port <- setting "--port" args
        n <- number port
        println "the port is ${n}"
    in Ok "${host}:${n}"

-- mapErr converts the error, if the let passes another type of error on
described : [String] -> Result Int String
described args =
    let text <- mapErr show (setting "--port" args)
    in Ok (text |> parseInt |> withZero)

withZero m =
    match m
        when Just n ->
            n
        when Nothing ->
            0

-- The same for Maybe: Nothing ends the let
sum : String -> String -> Maybe Int
sum a b =
    let
        x <- parseInt a
        y <- parseInt b
    in Just (x + y)

test "an Err ends the let" =
    assert address ["--host", "localhost", "--port", "8080"] == Ok "localhost:8080"
    assert address ["--port", "8080"] == Err (Missing "--host")
    assert address ["--host", "localhost", "--port", "x"] == Err (NotANumber "x")
    assert described ["--port", "8080"] == Ok 8080
    assert described [] == Err "Missing --port"

test "Nothing ends the let" =
    assert sum "1" "2" == Just 3
    assert sum "1" "two" == Nothing

test "a test has such lines too" =
    println "nothing needs a name"
    let _ = address [] -- ignores the result
    assert sum "0" "0" == Just 0
