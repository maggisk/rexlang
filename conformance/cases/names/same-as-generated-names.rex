-- Names that look like those that the compiler makes up.
-- expect:
--   6 10 2
--   12 x 3 4
--   1 2

import Std:IO (println)

x_2 = 4

x x_1 =
    let
        x = x_1 + 1
        x_2 = x + 1
        x_3 = x_2
    in x_3 * 2

rex_main = 5

rex_main__f a = a + a

type T_1 = T_1 Int

type T = T_1_T Int

impl_Show_T_show _ = "x"

impl Show T where
    show t =
        match t
            when T_1_T n ->
                "${n}"

f rex_Main__x_2 _t1 =
    let
        _t = rex_Main__x_2 + x_2
        fmt = _t1
        a0 = 2
    in "${_t} ${rex_main * a0} ${fmt}"

main_1 =
    match (1, 2)
        when (any, int64) ->
            "${any} ${int64}"

export
main _ =
    let
        _ = println (f 2 2)
        n = match T_1 3
            when T_1 n ->
                n
        _ = println "${x (rex_main__f 2)} ${impl_Show_T_show 1} ${n} ${show (T_1_T 4)}"
        _ = println main_1
    in 0
