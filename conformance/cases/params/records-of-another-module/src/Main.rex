-- Records and constructors as parameters: some of the fields, in each other, and of another module by its name.
-- expect:
--   6
--   box
--   3
--   [2, 3]
--   3
--   a

import Shapes.Box as B
import Shapes.Box (Size)
import Std:IO (println)
import Std:List (map)

area (B.Size { width = w, height = h }) = w * h

label (B.Box { label = l }) = l

height (B.Box { size = Size { height = h } }, _) = h

export
main _ =
    let
        box = B.Box { size = B.Size { width = 2, height = 3 }, label = "box", id = B.Id "a" 3 }
        println (area box.size)
        println (label box)
        println (height (box, 1))
        println ([box.size, Size 3 4] |> map (\(Size { width = w }) -> w))
        number (B.Id _ n) = n
        println (number box.id)
        println ((\(B.Box { id = B.Id text _ }) -> text) box)
    in 0
