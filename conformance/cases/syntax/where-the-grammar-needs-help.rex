-- The forms that the README recommends in "Where the grammar needs help".
-- expect:
--   Just Task { name = a, done = true }
--   1 1 1 1 a a a 1000.0 3
--   Box Size { width = 2 }

import Std:IO (println)
import Std:List as List
import Std:Maybe (Just, Nothing, Maybe)

type Task = { name : String, done : Bool }
type Owner = { task : Task }
type Size = { width : Int }
type Shape = Dot | Box Size

task =
    Task { name = "a", done = false }

let (Task { name = top }) = task

ownerOf t =
    Owner { task = t }

change t =
    Just ({ t | done = true })

inside x =
    match x
        when Just (Task { done = true }) ->
            1
        when _ ->
            0

number list =
    match list
        when [(Just n) | _] ->
            n
        when _ ->
            0

done list =
    match list
        when [(Task { done = true }) | _] ->
            1
        when _ ->
            0

minusOne x =
    match x
        when n ->
            if n == -1 then
                1
            else
                0

nameOf t =
    let (Task { name = n }) = t in n

owned t =
    let o = ownerOf t in o.task.name

export
main _ =
    let
        _ = println (change task)
        done1 = Task { name = "b", done = true }
        _ = println "${inside (Just done1)} ${number [Just 1]} ${done [done1]} ${minusOne (-1)} ${top} ${nameOf task} ${owned task} ${1000.0} ${List.length [1, 2, 3]}"
        _ = println (Box (Size { width = 2 }))
    in 0
