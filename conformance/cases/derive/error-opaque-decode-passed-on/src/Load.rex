import Std:Json.Decode (Decode, DecodeError, decodeString, decoder)
import Std:Result (Result)

export
all : Decode a => String -> Result [a] DecodeError
all text = decodeString decoder text
