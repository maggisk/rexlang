import Std:IO (readFile)
import Std:Net (tcpConnect)
import Std:Result (Ok, Err)

export
about = "/about"

export
load path =
    match readFile path
        when Ok text ->
            text
        when Err e ->
            e

connect = \_ -> tcpConnect "localhost" 80
