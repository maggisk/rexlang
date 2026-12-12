export type Msg = Click Int | Other

export type Model = { count : Int }

export
init : Model
init = Model { count = 1 }

export
update : Msg -> Model -> Model
update msg model =
    match msg
        when Click n ->
            { model | count = model.count + n }
        when Other ->
            model
