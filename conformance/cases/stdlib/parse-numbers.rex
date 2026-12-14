-- The whole text has to be a number, as a person writes it. There can be white space around it.
-- expect:
--   Just 42 Just -7 Just 7 Just 7 Just 0
--   Just 42 Just 42
--   Nothing Nothing Nothing Nothing Nothing Nothing
--   Nothing Nothing Nothing Nothing Nothing
--   Just 9007199254740991 Just -9007199254740992 Just 9007199254740992
--   Nothing Nothing
--   Just 1.5 Just -0.5 Just 5.0 Just 1000.0 Just 0.025 Just -0.0 Just 7.0
--   Just 1.5 Just 0.0 Just 1.7976931348623157e+308
--   Nothing Nothing Nothing Nothing Nothing Nothing Nothing
--   Nothing Nothing Nothing Nothing Nothing Nothing
--   Nothing Nothing

import Std:IO (println)
import Std:String (parseInt, parseFloat)

export
main _ =
    let
        _ = println "${parseInt "42"} ${parseInt "-7"} ${parseInt "+7"} ${parseInt "007"} ${parseInt "-0"}"
        _ = println "${parseInt "  42\n"} ${parseInt " 42 　"}"
        _ = println "${parseInt "4x"} ${parseInt ""} ${parseInt " "} ${parseInt "-"} ${parseInt "+-4"} ${parseInt "4 2"}"
        _ = println "${parseInt "0x10"} ${parseInt "1_000"} ${parseInt "1e3"} ${parseInt "4.0"} ${parseInt "４２"}"
        _ = println "${parseInt "9007199254740991"} ${parseInt "-9007199254740992"} ${parseInt "0009007199254740992"}"
        _ = println "${parseInt "9223372036854775808"} ${parseInt "-99999999999999999999999"}"
        _ = println "${parseFloat "1.5"} ${parseFloat "-.5"} ${parseFloat "5."} ${parseFloat "1e3"} ${parseFloat "2.5E-2"} ${parseFloat "-0"} ${parseFloat "+7"}"
        _ = println "${parseFloat "\t1.5 "} ${parseFloat "1e-400"} ${parseFloat "1.7976931348623157e308"}"
        _ = println "${parseFloat "1.5x"} ${parseFloat ""} ${parseFloat "."} ${parseFloat "-"} ${parseFloat "e5"} ${parseFloat "1e"} ${parseFloat "1.2.3"}"
        _ = println "${parseFloat "NaN"} ${parseFloat "Infinity"} ${parseFloat "-inf"} ${parseFloat "0x10"} ${parseFloat "1_000.5"} ${parseFloat "0x1p-2"}"
        _ = println "${parseFloat "1e400"} ${parseFloat "-1e400"}"
    in 0
