import Std:Maybe (Just, Nothing)

export external getEnv : String -> Maybe String

export external getEnvOr : String -> String -> String
