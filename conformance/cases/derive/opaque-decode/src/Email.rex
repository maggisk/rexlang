import Std:Json.Decode (Decode, andThen, decoder, fail, string, succeed)
import Std:Result (Result, isOk)
import Std:String (contains)

export opaque type Email = Email String

export
make : String -> Email
make s = Email s

impl Decode Email where
    decoder =
        string |> andThen \s ->
            if contains "@" s then
                succeed (Email s)
            else
                fail "expected an address"

-- This one has no impl, so only this module can decode it.
export opaque type Token = Token Int

export type Session = { user : Email, token : Token }

-- The type argument is in no value, so the decoder has nothing to do with it.
export type Marked a = Marked Int

export
token : Int -> Token
token n = Token n

export
session : String -> Bool
session text = isOk (Session:decode text)
