import Std:List (map, filter, foldl)
import Std:Maybe (Maybe, Just, Nothing)


-- A String is a list of code points, the characters of Unicode, on both targets. All numbers here count those. What looks like one
-- character can be several: "é" can be an e and an accent after it, and many emoji are more than one.
--
-- White space is what Unicode calls White_Space, such as blanks, tabs, line breaks and the no-break space. A Float or an Int
-- becomes a String with show or toString, and back with parseFloat and parseInt.
--
-- Strings are ordered by their code points, so "Z" < "a" and "z" < "é".


-- # Builtins

export external length : String -> Int

test "length" =
    assert (length "hello" == 5)
    assert (length "" == 0)


-- | Each code point becomes the one that Unicode has for it, and none becomes several: ß stays ß. It does not depend on a language. Unicode gets
-- new letters now and then, and then an older browser or an older version of Go does not know how to change these.
export external toUpper : String -> String

test "toUpper" =
    assert ("hello" |> toUpper == "HELLO")


-- | The same the other way round. What is next to a letter does not matter, so Σ is always σ.
export external toLower : String -> String

test "toLower" =
    assert ("HELLO" |> toLower == "hello")


export external trim : String -> String

test "trim" =
    assert ("  hello  " |> trim == "hello")


export external trimLeft : String -> String

test "trimLeft" =
    assert (trimLeft "  hello  " == "hello  ")
    assert (trimLeft "" == "")


export external trimRight : String -> String

test "trimRight" =
    assert (trimRight "  hello  " == "  hello")
    assert (trimRight "" == "")


-- | Split a text at each place where another one is. With "" the parts are the code points.
export external split : String -> String -> [String]

test "split" =
    assert (split "," "a,b,c" == ["a", "b", "c"])


export external join : String -> [String] -> String

test "join" =
    assert (join "-" ["a", "b", "c"] == "a-b-c")


-- | The text of a value, as show gives it.
export
toString : Show a => a -> String
toString x = show x

test "toString" =
    assert (toString 42 == "42")
    assert (toString true == "true")


export external contains : String -> String -> Bool

test "contains" =
    assert (contains "ell" "hello")
    assert ("hello" |> contains "xyz" |> not)


export external startsWith : String -> String -> Bool

test "startsWith" =
    assert (startsWith "hel" "hello")
    assert ("hello" |> startsWith "bye" |> not)


export external endsWith : String -> String -> Bool

test "endsWith" =
    assert (endsWith "llo" "hello")
    assert ("hello" |> endsWith "bye" |> not)


-- | The code point with a number, where the first one has 0. Below 0 and after the last one there is Nothing.
export external charAt : Int -> String -> Maybe String

test "charAt" =
    assert (charAt 0 "hello" == Just "h")
    assert (charAt 4 "hello" == Just "o")
    assert (charAt 10 "hello" == Nothing)


-- | From a number on up to another one, which is not a part of it. What is below 0 counts as 0, and what is too large as the end. If
-- the second number comes before the first one, the result is "".
export external substring : Int -> Int -> String -> String

test "substring" =
    assert (substring 1 4 "hello" == "ell")
    assert (substring (-1) 9 "hello" == "hello")
    assert (substring 4 1 "hello" == "")


-- | Where a text is in another one for the first time, for charAt and substring.
export external indexOf : String -> String -> Maybe Int

test "indexOf" =
    assert (indexOf "ll" "hello" == Just 2)
    assert (indexOf "xyz" "hello" == Nothing)


-- | Replace a text everywhere by another one. "" is before the first code point and after each of them.
export external replace : String -> String -> String -> String

test "replace" =
    assert ("hello" |> replace "l" "r" == "herro")


-- | The first n code points, or fewer if there are not so many. With a number below 0 that is "".
export external take : Int -> String -> String

test "take" =
    assert (take 3 "hello" == "hel")
    assert (take 0 "hello" == "")
    assert (take 10 "hi" == "hi")
    assert (take 3 "" == "")


-- | The rest of it.
export external drop : Int -> String -> String

test "drop" =
    assert (drop 3 "hello" == "lo")
    assert (drop 0 "hello" == "hello")
    assert (drop 10 "hi" == "")
    assert (drop 3 "" == "")


-- | A text n times. With a number below 0 that is "".
export external repeat : Int -> String -> String

test "repeat" =
    assert (repeat 3 "ab" == "ababab")
    assert (repeat 0 "ab" == "")


-- | Put the first code point of the second argument in front, as often as it takes to have n code points.
export external padLeft : Int -> String -> String -> String

test "padLeft" =
    assert (padLeft 5 "0" "42" == "00042")
    assert (padLeft 5 "ab" "42" == "aaa42")
    assert (padLeft 5 "" "42" == "42")
    assert (padLeft 3 "0" "12345" == "12345")


-- | The same at the end.
export external padRight : Int -> String -> String -> String

test "padRight" =
    assert (padRight 5 "." "hi" == "hi...")
    assert (padRight 5 "ab" "hi" == "hiaaa")
    assert (padRight 5 "" "hi" == "hi")
    assert (padRight 3 "." "hello" == "hello")


-- | What is between white space.
export external words : String -> [String]

test "words" =
    assert (words "hello world" == ["hello", "world"])


-- | The lines of a text, without their ends, which are \n or \r\n. A line break at the end does not start another line.
export external lines : String -> [String]

test "lines" =
    assert (lines "a\nb\nc" == ["a", "b", "c"])
    assert (lines "a\r\n\n" == ["a", ""])


-- | The number that Unicode has for the first code point.
export external charCode : String -> Maybe Int

test "charCode" =
    assert (charCode "A" == Just 65)
    assert (charCode "" == Nothing)


-- | The code point with a number of Unicode. The numbers from 0xD800 to 0xDFFF are none: they are halves of pairs in UTF-16.
export external fromCharCode : Int -> Maybe String

test "fromCharCode" =
    assert (fromCharCode 65 == Just "A")
    assert (fromCharCode (-1) == Nothing)


-- | An Int in a text: a sign, if there is one, and the digits 0 to 9, with nothing else but white space around. What does not fit in an Int is
-- Nothing. In JavaScript that is all beyond 2^53, because it would be another number there.
export external parseInt : String -> Maybe Int

test "parseInt" =
    assert (parseInt "42" == Just 42)
    assert (parseInt "abc" == Nothing)
    assert (parseInt " +7\n" == Just 7)
    assert (parseInt "4x" == Nothing)


-- | A Float in a text: as for parseInt, but there can be a decimal point and an exponent, as in -1.5, .5, 5. and 2e-3. NaN and Infinity are no
-- numbers here, and what is too large is Nothing. Every Float that show writes with digits comes back as it was.
export external parseFloat : String -> Maybe Float

test "parseFloat" =
    assert (parseFloat "3.14" == Just 3.14)
    assert (parseFloat "abc" == Nothing)
    assert (parseFloat "2.5e-1" == Just 0.25)
    assert (parseFloat "1e999" == Nothing)


-- | The code points the other way round.
export external reverse : String -> String

test "reverse" =
    assert ("hello" |> reverse == "olleh")
    assert (reverse "" == "")
    assert (reverse "a" == "a")


-- | The code points, each as a String.
export external toList : String -> [String]

test "toList" =
    assert (toList "abc" == ["a", "b", "c"])
    assert (toList "" == [])


export external fromList : [String] -> String

test "fromList" =
    assert (fromList ["a", "b", "c"] == "abc")
    assert (fromList [] == "")


-- # Query


-- | Determine if a string is empty.
--
--     isEmpty "" == true
--     isEmpty "hi" == false
--
export
isEmpty : String -> Bool
isEmpty s =
    s == ""

test "isEmpty" =
    assert (isEmpty "")
    assert ("x" |> isEmpty |> not)
    assert (" " |> isEmpty |> not)


-- # Dedent


-- | Remove common leading whitespace from all lines.
-- Blank lines are ignored when computing the indentation level.
-- A trailing newline is preserved if present.
--
--     dedent "  hello\n  world\n" == "hello\nworld\n"
--     dedent "  hi\n    there\n" == "hi\n  there\n"
--
export
dedent : String -> String
dedent s =
    let
        countSpaces line =
            let rec go n chars =
                match chars
                    when [" "|rest] ->
                        go (n + 1) rest
                    when _ ->
                        n
            in go 0 (toList line)
        ls = lines s
        nonEmpty = filter (\l -> l != "") ls
        indent =
            foldl (\acc l -> let n = countSpaces l in if n < acc then n else acc) 999999999 nonEmpty
        stripped = map (\l -> if l == "" then "" else drop indent l) ls
        result = join "\n" stripped
    in
    if endsWith "\n" s then
        result ++ "\n"
    else
        result

test "dedent removes common indentation" =
    assert (dedent "  hello\n  world\n" == "hello\nworld\n")

test "dedent preserves relative indentation" =
    assert (dedent "  hi\n    there\n" == "hi\n  there\n")

test "dedent ignores blank lines" =
    assert (dedent "  a\n\n  b\n" == "a\n\nb\n")

test "dedent no-op on unindented" =
    assert (dedent "hello\nworld" == "hello\nworld")
