//go:build ignore

package main

import (
	rexlist "container/list"
	rexfmt "fmt"
	rexmath "math"
	rexos "os"
	rexsync "sync"
	rexatomic "sync/atomic"
	rextime "time"

	rexwho "rex_program/who"
)

// This file runs actors. docs/actors-spec.md of Rex has the rules, and the numbers in the comments are theirs. An actor is
// a goroutine with a mailbox.

// RexPid is the address of an actor. The reply of a call is one too, without a goroutine.
type RexPid struct {
	runner rexatomic.Uintptr // the goroutine of the actor, as who.Runs says it

	// What the actor took out of its mailbox at once, and how much of it was received. Only the actor uses this
	taken []any
	next  int

	mu      rexsync.Mutex
	mailbox []any         // the oldest message first
	wake    chan struct{} // gets something if the owner waits and can go on. It is made for the first wait
	waits   bool          // the owner waits
	sleeps  bool          // it waits without a timeout, see rexAwake
	ended   bool          // for a reply: its call has, or the target of it
	// Calls that wait for an answer of this actor: a list of their replies
	calls                *RexPid
	nextCall, beforeCall *RexPid // for a reply: its neighbours in that list, under the lock of the target
	isMonitored          bool    // there are monitors with this as target or watcher
	monitors, monitoring *rexlist.List
}

// The fields monitors (with this pid as target) and monitoring (as watcher) belong to rexMonitors. Nobody who holds
// the lock of a pid waits for this one, or for that of another pid.
var rexMonitors rexsync.Mutex

type rexMonitor struct {
	watcher, target     *RexPid
	msg                 any
	inTarget, inWatcher *rexlist.Element
}

// rexMostKept is how many messages a mailbox can have had that keeps its memory for the next ones.
const rexMostKept = 1024

// ---------------------------------------------------------------------------
// Mailboxes
// ---------------------------------------------------------------------------

// put adds a message to the mailbox. If the actor has ended, the message is dropped (7).
func (p *RexPid) put(msg any) {
	p.mu.Lock()
	if !p.ended {
		p.mailbox = append(p.mailbox, msg)
		p.wakeUp()
	}
	p.mu.Unlock()
}

// wakeUp lets the owner go on if it waits. The lock is held.
func (p *RexPid) wakeUp() {
	if p.stopWaiting() {
		p.wake <- struct{}{} // there is room for one, and it was taken out before the next wait
	}
}

// stopWaiting notes that the owner does not wait any more, and reports whether it did. The lock is held.
func (p *RexPid) stopWaiting() bool {
	if !p.waits {
		return false
	}
	p.waits = false
	if p.sleeps {
		rexAwake.Add(1)
	}
	return true
}

// startWaiting notes that the owner is about to wait at p.wake. The lock is held. If there is no timeout, rexFallAsleep has to
// follow without the lock.
func (p *RexPid) startWaiting(hasTimeout bool) {
	if p.wake == nil {
		p.wake = make(chan struct{}, 1)
	}
	p.waits, p.sleeps = true, !hasTimeout
}

// receive returns the oldest message. It waits for one until something comes out of timeout, which can be nil.
func (p *RexPid) receive(timeout <-chan rextime.Time) (msg any, ok bool) {
	if p.next == len(p.taken) && !p.takeAll(timeout) {
		return nil, false
	}
	msg = p.taken[p.next]
	p.taken[p.next] = nil
	p.next++
	return msg, true
}

// takeAll empties the mailbox into p.taken, which is used up. If there is nothing, it waits.
func (p *RexPid) takeAll(timeout <-chan rextime.Time) bool {
	// The next messages go to empty. If there were many, Go gets that memory back before this waits. There is never room for many more
	// than there were
	var empty []any
	if len(p.taken) <= rexMostKept {
		empty = p.taken[:0]
	}
	p.taken, p.next = nil, 0
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.mailbox) == 0 {
		p.startWaiting(timeout != nil)
		p.mu.Unlock()
		if timeout == nil {
			rexFallAsleep()
		}
		select {
		case <-p.wake:
			p.mu.Lock()
		case <-timeout:
			p.mu.Lock()
			if p.stopWaiting() {
				return false
			}
			<-p.wake // a message came at the same time
		}
	}
	p.taken, p.mailbox = p.mailbox, empty
	return true
}

// own requires that the actor p itself runs this (9, 10, 15).
func (p *RexPid) own(function string) {
	if me := rexwho.Runs(); p.runner.Load() != me || rexIsInHost(me) {
		panic(rex_fail(function + " got the pid of another actor. Only an actor itself can take messages out of its mailbox"))
	}
}

// rex_receive waits for a message (9).
func rex_receive(me any) any {
	p := me.(*RexPid)
	p.own("receive")
	msg, _ := p.receive(nil)
	return msg
}

// rex_receiveTimeout waits for a message for some milliseconds (10). It returns nil if none has come.
func rex_receiveTimeout(me any, ms int64) *any {
	p := me.(*RexPid)
	p.own("receiveTimeout")
	var timeout <-chan rextime.Time
	if p.next == len(p.taken) && p.isEmpty() {
		if ms <= 0 {
			return nil
		}
		const most = rexmath.MaxInt64 / int64(rextime.Millisecond)
		if ms > most {
			ms = most
		}
		timer := rextime.NewTimer(rextime.Duration(ms) * rextime.Millisecond)
		defer timer.Stop()
		timeout = timer.C
	}
	if msg, ok := p.receive(timeout); ok {
		return &msg
	}
	return nil
}

func (p *RexPid) isEmpty() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.mailbox) == 0
}

// ---------------------------------------------------------------------------
// Start and end
// ---------------------------------------------------------------------------

// rex_spawn starts an actor.
func rex_spawn(f any) any {
	p := &RexPid{}
	rexAwake.Add(1)
	go func() {
		p.runner.Store(rexwho.Runs())
		defer rexFallAsleep()
		defer p.end()
		if failed := rexCatch(func() { f.(func(any) any)(p) }); failed != "" {
			rexfmt.Fprintln(rexos.Stderr, "in an actor: "+failed) // before anybody sees that it has ended (6)
		}
	}()
	return p
}

// end is what happens once an actor has ended, or the call that a reply is for. Nothing of it is left but the pid.
func (p *RexPid) end() {
	p.mu.Lock()
	p.ended = true
	p.runner.Store(0) // Go can use the number for another goroutine now
	p.mailbox, p.taken, p.next, p.wake = nil, nil, 0, nil
	calls, isMonitored := p.calls, p.isMonitored
	p.calls = nil
	p.mu.Unlock()
	for calls != nil { // these end first, so nothing that is sent from now on is an answer (12)
		reply := calls
		calls = reply.nextCall // nobody changes it after the target has ended
		reply.mu.Lock()
		reply.ended = true
		reply.wakeUp()
		reply.mu.Unlock()
	}
	if !isMonitored {
		return
	}
	rexMonitors.Lock()
	defer rexMonitors.Unlock()
	if p.monitors != nil {
		for e := p.monitors.Front(); e != nil; e = e.Next() {
			m := e.Value.(*rexMonitor)
			m.watcher.monitoring.Remove(m.inWatcher)
			m.watcher.put(m.msg)
		}
	}
	if p.monitoring != nil {
		for e := p.monitoring.Front(); e != nil; e = e.Next() {
			m := e.Value.(*rexMonitor)
			m.target.monitors.Remove(m.inTarget)
		}
	}
	p.monitors, p.monitoring = nil, nil
}

// rex_monitor sends a message to watcher once target has ended (11).
func rex_monitor(watcher, target, msg any) {
	m := &rexMonitor{watcher: watcher.(*RexPid), target: target.(*RexPid), msg: msg}
	// hasEnded reports that, or makes sure that the end of p takes care of its monitors
	hasEnded := func(p *RexPid) bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.isMonitored = p.isMonitored || !p.ended
		return p.ended
	}
	rexMonitors.Lock()
	defer rexMonitors.Unlock()
	switch {
	case hasEnded(m.watcher):
	case hasEnded(m.target):
		m.watcher.put(msg)
	default:
		if m.target.monitors == nil {
			m.target.monitors = rexlist.New()
		}
		if m.watcher.monitoring == nil {
			m.watcher.monitoring = rexlist.New()
		}
		m.inTarget, m.inWatcher = m.target.monitors.PushBack(m), m.watcher.monitoring.PushBack(m)
	}
}

func rex_send(pid any, msg any) any {
	pid.(*RexPid).put(msg)
	return nil
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// rex_call sends what f makes of a new pid to target, and waits for the first message to this pid (12). ok is false if the
// target has ended instead. function is call or tryCall.
func rex_call(target, f any, function string) (answer any, ok bool) {
	t, reply := target.(*RexPid), &RexPid{}
	msg := f.(func(any) any)(reply)
	t.mu.Lock()
	isLate := t.ended
	if !isLate {
		if reply.nextCall = t.calls; t.calls != nil {
			t.calls.beforeCall = reply
		}
		t.calls = reply
		t.mailbox = append(t.mailbox, msg)
		t.wakeUp()
	}
	t.mu.Unlock()

	reply.mu.Lock()
	reply.ended = reply.ended || isLate
	if len(reply.mailbox) == 0 && !reply.ended {
		reply.startWaiting(false)
		reply.mu.Unlock()
		if rexwho.Runs() == rexMainRunner {
			rexMainCall = reply
		}
		rexFallAsleep()
		<-reply.wake
		reply.mu.Lock()
	}
	hasEnded := reply.ended
	if ok = len(reply.mailbox) > 0; ok { // also if the target has ended since
		answer = reply.mailbox[0]
	}
	reply.mu.Unlock()

	reply.end()
	t.mu.Lock()
	if !t.ended { // otherwise there is no list any more
		if reply.beforeCall != nil {
			reply.beforeCall.nextCall = reply.nextCall
		} else {
			t.calls = reply.nextCall
		}
		if reply.nextCall != nil {
			reply.nextCall.beforeCall = reply.beforeCall
		}
		reply.nextCall, reply.beforeCall = nil, nil // somebody can keep the pid
	}
	t.mu.Unlock()
	if !ok && !hasEnded {
		panic(rex_fail(function + " waits for an answer that cannot come, because everything else waits too"))
	}
	return answer, ok
}

// ---------------------------------------------------------------------------
// If main waits for ever
// ---------------------------------------------------------------------------

// If main waits and nothing can wake it or anybody else, it fails (14). Go would say so too, but with the stack traces
// of all goroutines.
//
// rexAwake is how many can do something: main, the actors, and the handlers of HTTP requests, without those that wait for a
// message and have no timeout. It is exact. Who starts an actor or wakes somebody counts them before it goes on, and is
// counted itself until then. Everybody stops to count with the last thing that they do: when others can wake them
// already, or when all of the end of an actor is done. So if the counter gets to 0, nobody is left who could wake anybody, and
// whoever was the last one tells main.
//
// Only companion files could still do that. If one of them gets something from the program with which it can, rexHostCanWake is true
// (see hostCanWake in golang.go), and then main just waits.
var (
	rexAwake      rexatomic.Int64
	rexMainRunner uintptr // the goroutine of main
	rexMainCall   *RexPid // the reply that main waits for
)

// rexStart has to run first.
func rexStart() {
	rexMainRunner = rexwho.Runs()
	rexAwake.Add(1)
}

// rexFallAsleep is the last thing that an actor, main or a handler does before it waits without a timeout, or at its end.
func rexFallAsleep() {
	if rexAwake.Add(-1) == 0 && !rexHostCanWake { // main waits too
		rexMainCall.mu.Lock()
		rexMainCall.wakeUp()
		rexMainCall.mu.Unlock()
	}
}

// ---------------------------------------------------------------------------
// Code that the host runs
// ---------------------------------------------------------------------------

// A function of the program that a companion file calls is no actor (15), also if it runs in the goroutine of one.
var (
	rexHosts  rexsync.Map // the goroutines that are in a companion function, as far as it matters (see emitDExternal in golang.go)
	rexInHost rexatomic.Int32
)

// rexEnterHost notes that this goroutine is in a companion function until leave is called.
func rexEnterHost() (leave func()) {
	me := rexwho.Runs()
	if _, isInside := rexHosts.LoadOrStore(me, true); isInside {
		return func() {}
	}
	rexInHost.Add(1)
	return func() {
		rexHosts.Delete(me)
		rexInHost.Add(-1)
	}
}

func rexIsInHost(goroutine uintptr) bool {
	if rexInHost.Load() == 0 { // nearly always
		return false
	}
	_, isInside := rexHosts.Load(goroutine)
	return isInside
}

// rex__apply is how companion files call a function of the program. It can be one that such a file has made around it, and that the
// program calls like any other, so this is not always inside of a companion function.
func rex__apply(f any, arg any) any {
	if !rexIsInHost(rexwho.Runs()) {
		defer rexEnterHost()()
	}
	return f.(func(any) any)(arg)
}
