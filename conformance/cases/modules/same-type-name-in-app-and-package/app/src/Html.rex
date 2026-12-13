export type Html = Text String

export type Size = Small | Large

impl Show Html where
    show html =
        match html
            when Text s ->
                "app " ++ s

impl Show Size where
    show size =
        match size
            when Small ->
                "app small"
            when Large ->
                "app large"
