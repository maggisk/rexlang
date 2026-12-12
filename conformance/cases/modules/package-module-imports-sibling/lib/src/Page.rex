import Html (paragraph, render)

export
page : String -> String
page s = render (paragraph s)
