export type Node = Paragraph String

export
paragraph : String -> Node
paragraph s = Paragraph s

export
render : Node -> String
render node =
    match node
        when Paragraph s ->
            "<p>" ++ s ++ "</p>"
