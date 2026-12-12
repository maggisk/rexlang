export type User = { name : String, age : Int }

export type Pet = { name : String, kind : String, age : Int }

export type Home = { name : String, owner : User }

export
greet : User -> String
greet u = "hi " ++ u.name

export
greetPet : Pet -> String
greetPet pet = "hi " ++ pet.name

export
birthday : User -> User
birthday u = { u | age = u.age + 1 }

export
petBirthday : Pet -> Pet
petBirthday pet = { pet | age = pet.age + 1 }
