import Std:Result (Result)

export platform twice : Int -> Int

export platform version : Int

export platform check : Int -> Result Int String

export platform collect : ((a -> [a] -> [a]) -> [a]) -> [a]
