export type Msg = Type String | Other

export type Model = { text : String }

export
init : Model
init = Model { text = "b" }

export
update : Msg -> Model -> Model
update msg model =
    match msg
        when Type s ->
            { model | text = model.text ++ s }
        when Other ->
            model
