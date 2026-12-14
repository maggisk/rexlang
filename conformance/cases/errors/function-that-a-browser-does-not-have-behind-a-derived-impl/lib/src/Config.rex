import Std:Env (getEnvOr)

export type Home = Home

export
home = Home

impl Show Home where
    show _ = getEnvOr "REX_IS_NEVER_SET" "?"
