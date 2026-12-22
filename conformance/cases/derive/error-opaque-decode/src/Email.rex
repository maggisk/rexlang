import Std:Result (isOk)

export opaque type Email = Email String

export type Person = { name : String, email : Email }

-- The module itself can use the decoder. That changes nothing for others.
export
works = isOk (Person:decode "")
