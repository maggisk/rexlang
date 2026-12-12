-- Signatures say which record has the field, here and in an imported module.
-- expect:
--   hi Ann, hi Rex
--   2 5
--   Home 3
--   Bea 4

import Std:IO (println)
import People (greet, greetPet, birthday, petBirthday, User, Pet, Home)

rename : Home -> String -> Home
rename home name = { home | owner.name = name }

older : Home -> Home
older home = { home | owner.age = home.owner.age + 1 }

get : Home -> User
get home = home.owner

set : Home -> User -> Home
set home user = { home | owner = user }

describe : Home -> String
describe home = "${home.owner.name} ${home.owner.age}"

export
main _ =
    let
        ann = User { name = "Ann", age = 1 }
        rex = Pet { name = "Rex", kind = "dog", age = 4 }
        home = Home { name = "Home", owner = User { name = "Ann", age = 3 } }
        _ = println "${greet ann}, ${greetPet rex}"
        _ = println "${(birthday ann) |> (\p -> p.age)} ${(petBirthday rex) |> (\p -> p.age)}"
        _ = println "${home.name} ${home.owner.age}"
        _ = println (describe (set home (get (older (rename home "Bea")))))
    in 0
