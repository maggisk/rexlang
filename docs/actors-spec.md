# Actors and failures

What an actor does, and what happens when something goes wrong. It is the same in a native program and in a
browser, unless this page says otherwise. `conformance/cases/actors` and `conformance/cases/failures` check it on both.

```rex
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call, tryCall, monitor, CallError, ActorDied)
```

An **actor** is a function that runs on its own and has a mailbox. `spawn` starts one and returns its address,
a `Pid a` for messages of type `a`. The function gets the same pid, so it can read its mailbox and tell others where
to send to.

```rex
import Std:IO (println)

type Msg = Add Int | Get (Pid Int)

counter = spawn \me ->
    let rec loop total =
        match receive me
            when Add n ->
                loop (total + n)
            when Get reply ->
                let _ = send reply total
                in loop total
    in loop 0

export
main _ =
    let
        _ = send counter (Add 2)
        _ = println "${call counter Get}"
    in 0
```

## Programs

1. A program ends when `main` returns, and the result is its exit code. Actors that still run then are stopped, wherever
   they are. A browser is different: there is no exit code, the page stays, and actors go on whenever something wakes them. A
   program for the browser that runs in Node.js ends like a native one, unless there is a `document`.
2. If `main` or a constant fails, the program ends with exit code 1. In a browser, actors are stopped then too, and callbacks of
   events (`jsCallback`) do nothing any more.
3. These are **failures**. Each prints one line on stderr, without a stack trace. It says where in the source that was, with the name of the file if it is another one than that of `main`. For a failure in the standard library, and for those that a companion file makes (`rex_fail`), it does not. (It only becomes more than a line if the text of an `error` has line breaks, and for an `assert` in a test that compares two values: two more lines show them.)

   | | Line |
   |---|---|
   | `error "boom"` | `error: boom (line 3)`, in another file `error: boom (line 3 of src/Text.rex)` |
   | `todo "later"` | `TODO: later (line 3)` |
   | `assert` with `false` | `assert failed at line 3`, in another file than that of `main` `assert failed at line 3 of src/Text.rex` |
   | `n / 0` with Ints | `error: division by zero (line 3)` |
   | `n % 0` | `error: modulo by zero (line 3)` |
   | `receive` with the pid of somebody else (9) | `error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox` |
   | `call` without an answer (12) | `error: call got no answer, because the actor has ended` |
   | `main` waits for ever (14) | `error: call waits for an answer that cannot come, because everything else waits too` |
   | a response of an HTTP handler with a status that HTTP does not have | `error: the status of the response is 99, but HTTP only has those from 100 to 999` |
   | recursion that is too deep, in JavaScript, see below | `error: the recursion is too deep` |
   | `call` where JavaScript cannot wait, see below | `error: call cannot wait here, because JavaScript called this code and has to go on first` |

   `receiveTimeout` and `tryCall` say the same with their own names.
4. Whatever else a companion file throws, a panic in Go or an exception in JavaScript, ends the same things in the same way. But it keeps
   its stack trace, because the author of that file needs it.
5. In a test, a failure ends that test only: `FAIL: name — error: boom (line 3)`. Actors that it has started go on until all tests are done. If a constant
   fails, no test runs. A test that waits for ever fails too (14), but not in a native program with a companion file that could wake an actor: there
   it ends the whole run with Go's message, and nothing says how the other tests went.

`Std:Result.try` runs a function and returns `Err DivisionByZero` or `Err ModuloByZero` if it fails with one of these two, also if that happens in a
function that this one calls. All other failures go through it.

## Actors

6. An actor ends when its function returns or fails. A failure prints its line with `in an actor: ` in front, as in `in an actor: error: boom (line 3)`. It
   ends nothing else. The line is there before anybody can see that the actor has ended.
7. A mailbox has no limit, and `send` never waits. A message to an actor that has ended is dropped, and so are those that it has not read.
8. Messages from one actor to another arrive in the order in which they were sent. Nothing else about order is promised: not between
   different senders, and not which actor runs first. `main` counts as one sender.
9. `receive me` takes the oldest message out of the mailbox, or waits until there is one. Only the actor itself can do that. With any
   other pid it is a failure, and so it always is in `main`, in a constant and in a test: they have no mailbox.
10. `receiveTimeout me ms` waits for at most that many milliseconds, and returns a `Maybe`. With 0 or less it looks into the mailbox and does not wait.
    Who may use it is as for `receive`.
11. `monitor watcher target msg` sends `msg` to the watcher once the target has ended, whatever the reason, and after everything that the target itself has
    sent to the watcher. If the target has ended already, the message comes now. Each `monitor` sends its message once, also if there are
    several for the same two.
12. `call target f` makes a new pid, sends `f reply` to the target, and waits for the first message to `reply`. If the target has ended, or ends before
    there is an answer, the call fails, and so does who called. That is also so if the target has given `reply` to another
    actor. An answer that is there in time counts, even if the target has ended since. `reply` ends with the call, or with the target, before monitors hear
    of that end. Later messages to it are dropped, also one that a monitor sends.
13. `tryCall` is `call` with a result: `Ok answer`, or `Err ActorDied` where `call` fails because the target has ended. Everything else that can go wrong in a
    `call` is a failure here too.

    ```rex
    export type CallError = ActorDied

    tryCall : Pid b -> (Pid a -> b) -> Result a CallError
    ```
14. If `main`, a constant or a test waits in a `call`, all actors wait too, and nothing else can wake one of them, then it fails. What can wake them
    is a timer (`receiveTimeout`), a connection, a server or reading input. In a browser there can always be another event, so there it waits on.

    A companion file can wake an actor too, whenever it likes, if it knows something of the program: a function, a `Pid`, or a value of which it does not know
    what it is. Rex cannot see what such a file is going to do. So if a native program uses an external with one of these in its type, also inside of
    other types or as a type parameter, then `main` just waits, and so does a test. If Go finds out that nothing can happen any more, it ends the program with its own message (`fatal error: all
    goroutines are asleep`) and exit code 2. If a companion file uses C, Go does not find out. The externals of the standard library do not count.

## Code that the host runs

A handler of `Std:Http.Server`, a callback of an event (`jsCallback`) and any function of Rex that a companion file calls, now or later, wherever it
has it from.

15. Such code is no actor, also if an actor has called the companion file. So `receive` and `receiveTimeout` fail in it (9). `send`, `spawn`, `monitor`, `call`
    and `tryCall` work.
16. A failure in an HTTP handler gives the status 500 and prints `in an HTTP handler: ` and its line, and the server goes on. A
    failure in an event of a browser prints `in an event handler: ` and its line, and the page goes on.

    Only `Result.try` ever makes a value of a failure. If the program calls a companion file or JavaScript (`jsCall`, `jsNew`, `jsGet`, `jsSet`), and that calls a function of the program before it
    returns, then a failure of this function goes through it to who called. So `jsCall` does not make an `Err` of it. JavaScript can catch it on the way, and that is its
    decision: `jsCall "click"` on an element returns `Ok`, because a browser treats what a handler throws like in any other event. So does `jsNew "Promise"`, because
    a Promise keeps what its function throws. If nobody handles it there, the line with `in an event handler: ` is printed, also in Node.js without a page, and everything
    else goes on.

    In a goroutine that a companion file in Go has started itself there is nobody to go to. Go ends the program with the message of a panic and exit code 2.

## What is different in JavaScript

JavaScript does one thing at a time. The actors take turns, and one that computes holds up everything else, also the page.

- An event, such as a click, a timer or a message from a companion file, runs all actors at once until everybody waits. So the page has changed
  when the handler of the click returns. If that does not end, the page gets a turn now and then.
- Code that the host runs has to return before anything else can happen. So a `call` in it only works if the actors can answer right away. If
  the answer needs a timer, an event or something that is being loaded, or an actor that itself waits for a companion file to return, the
  `call` fails with the last line of the table. If other actors always have something to do, that takes 5 seconds, in which nothing else happens. An event
  handler that needs such an answer starts an actor for it.
- Recursion can be too deep, and that is a failure. But code that may wait for a message uses no stack of JavaScript, so there the only limit is the memory: endless recursion
  there ends Node.js or the page, as it does with a native program, where recursion can be far deeper and Go then ends the program with a message of its own.

In a native program the actors run at the same time, on all processors.
