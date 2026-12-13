import Std:String (substring)

export type Role = Admin | Guest

export opaque type Email = Email String

export
email : String -> Email
email s = Email s

-- What is in an opaque type can be hidden
impl Show Email where
    show e =
        match e
            when Email s ->
                substring 0 2 s ++ "..."

export type User = { name : String, email : Email, role : Role }
