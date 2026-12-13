-- That start needs a Label follows from an impl of this module. It has one type, as if
-- the impl was in another module.
-- expect:
--   0 boxes:
--   1 boxes: box number 3
--   number 4

import Std:IO (println)
import Std:List (map)

trait Label a where
    label : a -> String

impl Label Int where
    label n = "number " ++ showInt n

type Box a = Box a

impl Label (Box a) where
    label b =
        match b
            when Box x ->
                "box " ++ label x

impl Label [a] where
    label xs =
        match xs
            when [] ->
                ""
            when [x|rest] ->
                " " ++ label x ++ label rest

count xs =
    match xs
        when [] ->
            0
        when [_|rest] ->
            1 + count rest

-- says what is in the boxes
unpack boxes =
    let _ = println (showInt (count boxes) ++ " boxes:" ++ label boxes)
    in boxes |> map \b ->
        match b
            when Box x ->
                x

start = unpack []

export
main _ =
    let
        _ = unpack (map Box (3 :: start))
        _ = println (describe (4 :: start))
    in 0

describe xs =
    match xs
        when [] ->
            "nothing"
        when [x|_] ->
            label x
