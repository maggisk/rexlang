export opaque type Email = Email String

export
make : String -> Email
make s = Email s

impl Show Email where
    show email =
        match email
            when Email s ->
                s
