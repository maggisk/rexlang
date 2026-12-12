-- expect:
--   Ann York 30
--   Bob Rome 30, Ann York
--   Cid Ann

import Std:IO (println)

type Address = { city : String, zip : Int }

type User = { name : String, address : Address, age : Int }

describe u =
    match u
        when User { name = n, address = Address { city = c } } ->
            "${n} ${c}"

export
main _ =
    let
        ann = User { name = "Ann", address = Address { city = "York", zip = 1 }, age = 30 }
        _ = println "${ann.name} ${ann.address.city} ${ann.age}"
        bob = { ann | address.city = "Rome", name = "Bob" }
        _ = println "${describe bob} ${bob.age}, ${describe ann}"
        cid = { bob | name = "Cid" }
        _ = println "${cid.name} ${ann.name}"
    in 0
