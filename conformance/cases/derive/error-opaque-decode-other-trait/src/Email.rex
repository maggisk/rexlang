import Std:String (contains)

export opaque type Email = Email String

export
make : String -> Email
make s =
    if contains "@" s then
        Email s
    else
        Email "nobody@nowhere"
