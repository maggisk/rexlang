-- Impls are chosen from types, so a type of the host language can have some too.
-- expect:
--   a pid
--   [a pid]
--   Just a pid

import Std:IO (println)
import Std:Process (Pid, spawn)
import Std:Maybe (Maybe, Just, Nothing)

trait Label a where
    label : a -> String

impl Label (Pid a) where
    label _ = "a pid"

impl Label (List a) where
    label xs =
        match xs
            when [x|_] ->
                "[" ++ label x ++ "]"
            when [] ->
                "[]"

impl Label (Maybe a) where
    label m =
        match m
            when Just x ->
                "Just " ++ label x
            when Nothing ->
                "Nothing"

export
main _ =
    let
        pid = spawn \_ -> ()
        _ = println (label pid)
        _ = println (label [pid])
        _ = println (label (Just pid))
    in 0
