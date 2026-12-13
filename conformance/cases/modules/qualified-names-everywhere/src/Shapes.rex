export trait Shape a where
    area : a -> Int

export type Size = { width : Int, height : Int }

export type Kind = Round Int | Flat

impl Show Size where
    show _ = "A.Model"

export
origin : Size
origin = Size { width = 0, height = 0 }
