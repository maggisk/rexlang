export opaque type Conf = { secret : Int -> Int }

export type Open = Open Conf Int

export
open : () -> Open
open _ = Open (Conf (\n -> n)) 1
