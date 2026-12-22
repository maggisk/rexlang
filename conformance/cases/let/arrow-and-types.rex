-- Which type <- is about, the types of errors, and what a let with it can be.
-- expect:
--   Ok 2
--   Err Read no file
--   Err Parse no number: x
--   Just [1]
--   Ok [1]
--   Ok (1, a)
--   Ok <3>
--   Err Read gone

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err, mapErr)

type Problem = Read String | Parse String

read : String -> Result String String
read path = if path == "" then Err "no file" else Ok path

number : String -> Result Int String
number text = if text == "1" then Ok 1 else Err "no number: ${text}"

-- the errors of both lines are converted, one of them inside of another let
load : String -> Result Int Problem
load path =
    let
        text <- mapErr Read (read path)
        n <-
            mapErr
                Parse
                (let
                    a <- number text
                    b <- number text
                 in Ok (a + b))
    in Ok n

-- the signature says what m is
listed : Maybe a -> Maybe [a]
listed m =
    let x <- m
    in Just [x]

-- only the type of the let says what g gives
wrapped : (() -> Result a e) -> Result [a] e
wrapped g =
    let x <- g ()
    in Ok [x]

-- nothing is written here, but the first line decides for the second
pair a g =
    let
        x <- read a
        y <- g x
    in Ok (y, x)

-- a method, and a value of any type
trait Get a where
    get : a -> Result a String

impl Get Int where
    get n =
        let m <- Ok (n + 1)
        in Ok m

shown : (Get a, Show a) => a -> Result String String
shown x =
    let y <- get x
    in Ok "<${y}>"

export
main _ =
    let
        println (load "1")
        println (load "")
        println (load "x")
        println (listed (Just 1))
        println (wrapped (\_ -> number "1"))
        println (pair "a" (\_ -> number "1"))
        println (shown 2)
        println (let x <- Err (Read "gone") in Ok (x + 1))
    in 0
