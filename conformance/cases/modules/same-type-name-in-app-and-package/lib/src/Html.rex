export type Html = Text String

export type Size = Small | Large

impl Show Html where
    show html =
        match html
            when Text s ->
                "lib <${s}>"

impl Show Size where
    show size =
        match size
            when Small ->
                "lib small"
            when Large ->
                "lib large"
