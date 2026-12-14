import Std:String (endsWith, join, length, take)
import Std:Maybe (Maybe, Just, Nothing)
import Std:List (reverse)
import Std:Result (Result, Ok, Err)


-- # Builtins

external jsonParse : String -> Result Json String

-- | A string as JSON has it, with the quotes.
external quote : String -> String


-- # Types


export type Json = JNull | JBool Bool | JStr String | JNum Float | JArr [Json] | JObj [(String, Json)]


-- # Parse


-- | Read a JSON text. If it is wrong, the error says where, and what was expected there.
--
--     parse "null" == Ok JNull
--     parse "{\"x\": 1}" == Ok (JObj [("x", JNum 1.0)])
--     parse "[1 2]" == Err "line 1, column 4: expected ',' or ']', but found '2'"
--
-- Objects keep the order of the text. If a key is there twice, the last value counts, at the place of the first one. It is an error if a number
-- is too large for a Float, or if there are more than 1000 lists and objects inside each other. Half a surrogate pair, as in
-- "\ud800", becomes U+FFFD.
export
parse : String -> Result Json String
parse s =
    jsonParse s

test "parse valid JSON" =
    import Std:Result (isOk)
    assert ("null" |> parse |> isOk)
    assert ("true" |> parse |> isOk)
    assert ("42" |> parse |> isOk)
    assert ("\"hello\"" |> parse |> isOk)
    assert ("[]" |> parse |> isOk)
    assert ("{}" |> parse |> isOk)
    assert ("[1, 2, 3]" |> parse |> isOk)
    assert ("{\"key\": \"value\"}" |> parse |> isOk)

test "parse invalid JSON" =
    import Std:Result (isErr)
    assert ("invalid" |> parse |> isErr)
    assert ("{unclosed" |> parse |> isErr)

test "errors say where" =
    assert (parse "[1 2]" == Err "line 1, column 4: expected ',' or ']', but found '2'")
    assert (parse "{\n  \"a\": nul\n}" == Err "line 2, column 8: expected a value, but found 'nul'")
    assert (parse "[" == Err "line 1, column 2: expected a value, but the text ends here")

test "order and keys that are there twice" =
    assert (parse "{\"b\": 1, \"10\": 2, \"2\": 3, \"b\": 4}" == Ok (JObj [("b", JNum 4.0), ("10", JNum 2.0), ("2", JNum 3.0)]))


-- # Stringify


-- | Write a Json value as text. NaN and infinity are null, because JSON does not have them.
--
--     stringify JNull == "null"
--     stringify (JBool true) == "true"
--     stringify (JStr "hi") == "\"hi\""
--
export
stringify : Json -> String
stringify j =
    write j [] |> reverse |> join ""

-- | Put the parts of a text in front of a list, the last one first. Joining them at the end takes far less time than making
-- a longer text for each.
write : Json -> [String] -> [String]
write j parts =
    match j
        when JNull ->
            "null" :: parts
        when JBool b ->
            (if b then "true" else "false") :: parts
        when JNum n ->
            numberText n :: parts
        when JStr s ->
            quote s :: parts
        when JArr [] ->
            "[]" :: parts
        when JArr items ->
            writeItems "[" items parts
        when JObj [] ->
            "{}" :: parts
        when JObj pairs ->
            writePairs "{" pairs parts

writeItems before items parts =
    match items
        when [] ->
            "]" :: parts
        when [item|rest] ->
            writeItems ", " rest (write item (before :: parts))

writePairs before pairs parts =
    match pairs
        when [] ->
            "}" :: parts
        when [(key, value)|rest] ->
            writePairs ", " rest (write value (": " :: quote key :: before :: parts))

-- | A number as JSON has it: without a decimal point if it is whole.
numberText : Float -> String
numberText n =
    if n - n != 0.0 then
        "null"
    else
        let text = show n
        in
        if endsWith ".0" text then
            take (length text - 2) text
        else
            text

test "stringify primitives" =
    assert (stringify JNull == "null")
    assert (stringify (JBool true) == "true")
    assert (stringify (JBool false) == "false")
    assert (stringify (JStr "hi") == "\"hi\"")

test "stringify number" =
    assert (stringify (JNum 0.0) == "0")
    assert (stringify (JNum 3.14) == "3.14")
    assert (stringify (JNum (-20.0)) == "-20")
    assert (stringify (JArr [JNum (0.0 / 0.0), JNum (1.0 / 0.0)]) == "[null, null]")

test "stringify array" =
    assert (stringify (JArr []) == "[]")
    assert (stringify (JArr [JNull]) == "[null]")
    assert (stringify (JArr [JBool true, JBool false]) == "[true, false]")

test "stringify object" =
    assert (stringify (JObj []) == "{}")
    assert (stringify (JObj [("x", JNum 1.0)]) == "{\"x\": 1}")

test "escape in strings" =
    assert (stringify (JStr "say \"hi\"") == "\"say \\\"hi\\\"\"")
    assert (stringify (JStr "line1\nline2") == "\"line1\\nline2\"")


-- # Encode helpers


-- | Create a JSON null.
export
encodeNull = JNull

-- | Create a JSON boolean.
export
encodeBool : Bool -> Json
encodeBool b = JBool b

-- | Create a JSON number from a float.
export
encodeNum : Float -> Json
encodeNum n = JNum n

-- | Create a JSON string.
export
encodeStr : String -> Json
encodeStr s = JStr s

-- | Create a JSON array from a Rex list of Json values.
export
encodeArr : [Json] -> Json
encodeArr lst = JArr lst

-- | Create a JSON object from a Rex list of (String, Json) pairs.
export
encodeObj : [(String, Json)] -> Json
encodeObj pairs = JObj pairs

test "encodeArr and encodeObj" =
    assert ([JNull, JBool true] |> encodeArr |> stringify == "[null, true]")
    assert ([("a", JNum 1.0), ("b", JNull)] |> encodeObj |> stringify == "{\"a\": 1, \"b\": null}")


-- # Decode helpers


-- | Look up a field in a JSON object's key-value pairs, returning Nothing if absent.
export
getField : String -> [(String, Json)] -> Maybe Json
getField key pairs =
    match pairs
        when [] ->
            Nothing
        when [(k, v)|rest] ->
            if k == key then
                Just v
            else
                getField key rest

test "getField" =
    let obj = [("x", JNum 1.0), ("y", JStr "hi")]
    assert (getField "x" obj == Just (JNum 1.0))
    assert (getField "z" obj == Nothing)
