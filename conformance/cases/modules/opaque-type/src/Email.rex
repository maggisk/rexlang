import Std:Result (Result, Ok, Err)
import Std:String (contains)

export opaque type Email = Email String

export
parse : String -> Result Email String
parse s =
    if contains "@" s then
        Ok (Email s)
    else
        Err "not an email"

export
text : Email -> String
text email =
    match email
        when Email s ->
            s
