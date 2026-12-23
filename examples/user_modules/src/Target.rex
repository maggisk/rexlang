-- What the program runs on. The files for the two targets define what is declared here


export platform target : String


export
describe : String -> String
describe name =
    "${name} on the ${target} target"
