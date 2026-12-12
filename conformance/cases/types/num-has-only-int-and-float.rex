-- rejects:
--   Num
--   Money

type Money = Money Int

double : Num a => a -> a
double x = x + x

export
main _ =
    match double (Money 1)
        when Money n ->
            n
