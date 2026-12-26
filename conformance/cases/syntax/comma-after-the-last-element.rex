-- The last element of a list, tuple, record or import can have a comma behind it, as in most languages. It adds nothing.
-- expect:
--   [1, 2]
--   (1, two)
--   3
--   [2, 3]
--   5
import Std:IO (println,)
import Std:List (
    map,
    length,
)

type Point = {
    x : Int,
    y : Int,
}

both : (Int, String,) -> (Int, String)
both (n, text,) = (n, text,)

export
main _ =
    let
        point = Point {
            x = 1,
            y = 2,
        }
    in
    let
        println [1, 2,]
        println (both (
            1,
            "two",
        ))
        println (point.x + point.y)
        println (map (\n -> n + 1) [
            1,
            2,
        ])
        println (sum { point | x = 3, } + length [()])
    in 0

sum p =
    match (p, [p.y,],)
        when (Point { x = x, }, [y,],) ->
            x + y - 1
        when _ ->
            0
