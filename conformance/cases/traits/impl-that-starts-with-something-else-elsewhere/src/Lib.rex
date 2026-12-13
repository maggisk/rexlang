export
trait Label a where
    label : a -> Int -> String

export
later : Label a => a -> Int -> String
later = label

export
impl Label Int where
    label a n = "${a}/${n}"
