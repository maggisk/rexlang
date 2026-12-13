import util:Text (shout)

export
greet : String -> String
greet name = shout ("hi " ++ name)
