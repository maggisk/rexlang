//go:build ignore

package main

// The functions for actors are part of the runtime (actors.go), because other companion files use them too.

func Std_Process_spawn(f any) any                      { return rex_spawn(f) }
func Std_Process_send(pid, msg any) any                { return rex_send(pid, msg) }
func Std_Process_receive(me any) any                   { return rex_receive(me) }
func Std_Process_receiveTimeout(me any, ms int64) *any { return rex_receiveTimeout(me, ms) }
func Std_Process_monitor(watcher, target, msg any)     { rex_monitor(watcher, target, msg) }

func Std_Process_call(target, f any) any {
	answer, ok := rex_call(target, f, "call")
	if !ok {
		panic(rex_fail("call got no answer, because the actor has ended"))
	}
	return answer
}

// The result is made here, because the error is no String.
func Std_Process_tryCall(target, f any) any {
	answer, ok := rex_call(target, f, "tryCall")
	if !ok {
		return Rex_Result_Err{F0: Rex_CallError_ActorDied{}}
	}
	return Rex_Result_Ok{F0: answer}
}
