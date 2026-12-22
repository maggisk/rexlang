-- x<-1 compares, unless it begins a line.
-- expect:
--   true false true false
--   less
--   [true]
--   true
--   x is less: true
--   true
--   true

import Std:IO (println)

less x = x<-1

lessInLines x =
    x
        <-1

export
main _ =
    let
        x = -5
        a = x<-1
        b = 5<-1
        c = (x)<-1
        d = x - 1 < -10
        println "${a} ${b} ${c} ${d}"
        if x<-1 then println "less" else println "not less"
        println [x<-1]
        println (x<-1)
        println "x is less: ${x<-1}"
        println (less x)
        println (lessInLines x)
    in 0
