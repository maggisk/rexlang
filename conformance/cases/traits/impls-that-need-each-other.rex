-- What Show (Block a) needs of a goes through two other impls. It may not matter
-- that Show (Expr Int) is used first.
-- rejects:
--   no Show instance for type Int -> Secret
-- shows:
--   show (Block (Run (Lit secret)))

import Std:IO (println)

type Expr a = Lit a | One (Stmt a) | Do (Block a)

type Stmt a = Run (Expr a)

type Block a = Block (Stmt a)

secret : Int -> Secret
secret _ = Secret

type Secret = Secret

impl Show (Expr a) where
    show e =
        match e
            when One s ->
                show s
            when Do b ->
                show b
            when Lit x ->
                show x

impl Show (Stmt a) where
    show s =
        match s
            when Run e ->
                show e

impl Show (Block a) where
    show b =
        match b
            when Block s ->
                show s

example = show (Lit 1)

export
main _ =
    let _ = println (show (Block (Run (Lit secret))))
    in 0
