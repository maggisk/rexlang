import Std:IO (print)

-- I/O builtins: print and readLine

greet name =
    print ("Hello, " ++ name ++ "!")

main _ =
    let greet "RexLang"
    in 0
