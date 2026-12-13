import Users (User, Admin, email)

export type Item = Item Int String

export type Order = { by : User, items : [Item] }

export type Member = Member User

export
first : () -> Order
first _ =
    Order { by = User { name = "ann", email = email "a@b.c", role = Admin }, items = [Item 2 "x"] }
