import Std:Env (getEnvOr)

export type Home = Home

export
home = Home

export
port = 80

read name = getEnvOr name "?"

impl Show Home where
    show _ = read "REX_IS_NEVER_SET"
