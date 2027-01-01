// Phase 5 concurrency code generation (spec 3.10, 6.2, 6.4):
// background blocks, together blocks and channels.
//
//	background              -> go func() { ... }()
//	together                -> one goroutine per statement, a
//	                           sync.WaitGroup, and the first
//	                           branch failure handed back
//	channel of text         -> make(chan string)
//	send "ready" to inbox   -> inbox <- "ready"
//	receive from inbox      -> <-inbox
//
// Channels are unbuffered, like Go's make(chan T): a send waits
// until a receive takes the value. That is the rendezvous the
// spec examples rely on (a background block sends, the main flow
// receives), and it keeps ordering explicit.
//
// Shared state: a background or together block the checker marked
// shared holds _tricksMu for its whole body (each together branch
// separately, so branches still run at the same time and only
// queue for the shared values themselves). When the surrounding
// code already holds the mutex — a route, a main statement, an
// outer together branch — together branches do not lock again,
// because the outer lock already covers them while together
// waits. A background block always locks inside its own
// goroutine when shared, even when launched from locked code:
// the launcher may unlock and finish long before the background
// work runs. The price of whole-body locking is that a block
// which waits on a channel while holding the mutex can deadlock
// against work that needs the mutex to send; channels themselves
// are never locked, so plain send/receive ping-pong is safe.
//
// Failures: a background failure is reported in plain words and
// stops only that block. A together branch failure is returned
// to the together statement, which then follows the usual rule
// for its context (try, task, route, background, main). Runtime
// failures inside either (a missing map key, a list position past
// the end) propagate the same way instead of stopping the
// program, and a recovered panic is reported the same way, so
// no panic stack ever reaches the user from concurrent work.
package codegen

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// inConcurrency reports whether generation is inside a background
// or together branch, where give, redirect and the request
// helpers cannot run (the checker rejects them; this is the
// codegen safety net).
func (g *generator) inConcurrency() bool {
	for _, ctx := range g.ctxStack {
		if ctx.kind == ctxBackground || ctx.kind == ctxTogether {
			return true
		}
	}
	return false
}

// concurrencyStatement generates background, together and send.
func (g *generator) concurrencyStatement(b *strings.Builder, stmt parser.Statement, level int) error {
	switch s := stmt.(type) {
	case *parser.BackgroundStatement:
		return g.backgroundStatement(b, s, level)
	case *parser.TogetherStatement:
		return g.togetherStatement(b, s, level)
	case *parser.SendStatement:
		return g.sendStatement(b, s, level)
	}
	return fmt.Errorf("tricks bug: unknown concurrency statement %T", stmt)
}

// backgroundStatement generates go func() { ... }(). The body
// runs in its own failure context: a failure is reported and
// stops only this block, whatever try or route launched it.
func (g *generator) backgroundStatement(b *strings.Builder, s *parser.BackgroundStatement, level int) error {
	g.needsFmt = true
	g.needsOs = true
	g.line(b, level, "go func() {")
	bodyLevel := level + 1
	// Recover first (registered first, so it runs last, after the
	// mutex unlock below): a panic in background work is reported
	// in plain words, never as a stack trace, and never kills the
	// program or the server.
	g.line(b, bodyLevel, "defer func() {")
	g.line(b, bodyLevel+1, "if _tricksRecovered := recover(); _tricksRecovered != nil {")
	g.line(b, bodyLevel+2, "fmt.Fprintf(os.Stderr, \"Oops — background work stopped: %v\\n\", _tricksRecovered)")
	g.line(b, bodyLevel+1, "}")
	g.line(b, bodyLevel, "}()")

	shared := g.info.StatementShared[s]
	if shared {
		g.needsSync = true
		g.line(b, bodyLevel, "_tricksMu.Lock()")
		g.line(b, bodyLevel, "defer _tricksMu.Unlock()")
	}

	savedInRoute, savedLockHeld := g.inRoute, g.lockHeld
	g.inRoute = false
	// The launcher's lock does not cover this goroutine; only a
	// lock taken here does.
	g.lockHeld = shared
	g.pushContext(errContext{kind: ctxBackground})
	err := g.statements(b, s.Body, bodyLevel)
	g.popContext()
	g.inRoute, g.lockHeld = savedInRoute, savedLockHeld
	if err != nil {
		return err
	}
	g.line(b, level, "}()")
	return nil
}

// togetherStatement runs every statement in the block at the same
// time and waits for all of them. The first branch failure (by
// the order branches finish and record it) becomes the together
// statement's failure; the other branches still run to the end.
func (g *generator) togetherStatement(b *strings.Builder, s *parser.TogetherStatement, level int) error {
	if len(s.Body) == 0 {
		return nil
	}
	g.needsSync = true
	g.labelCount++
	waitVar := fmt.Sprintf("_tricksWait%d", g.labelCount)
	errMuVar := fmt.Sprintf("_tricksTogetherMu%d", g.labelCount)
	errVar := fmt.Sprintf("_tricksTogetherErr%d", g.labelCount)

	g.line(b, level, "{")
	bodyLevel := level + 1
	g.line(b, bodyLevel, fmt.Sprintf("var %s sync.WaitGroup", waitVar))
	g.line(b, bodyLevel, fmt.Sprintf("var %s sync.Mutex", errMuVar))
	g.line(b, bodyLevel, fmt.Sprintf("var %s error", errVar))
	g.line(b, bodyLevel, fmt.Sprintf("%s.Add(%d)", waitVar, len(s.Body)))

	shared := g.info.StatementShared[s]
	branchLock := shared && !g.lockHeld
	for _, branch := range s.Body {
		g.line(b, bodyLevel, "go func() {")
		branchLevel := bodyLevel + 1
		g.line(b, branchLevel, fmt.Sprintf("defer %s.Done()", waitVar))
		// The branch body is a small closure returning its
		// failure, so fail and fallible calls return from the
		// branch instead of the surrounding code.
		g.line(b, branchLevel, "_tricksBranchErr := func() (err error) {")
		innerLevel := branchLevel + 1
		g.line(b, innerLevel, "defer func() {")
		g.line(b, innerLevel+1, "if _tricksRecovered := recover(); _tricksRecovered != nil {")
		g.needsFmt = true
		g.line(b, innerLevel+2, "err = fmt.Errorf(\"%v\", _tricksRecovered)")
		g.line(b, innerLevel+1, "}")
		g.line(b, innerLevel, "}()")
		if branchLock {
			g.line(b, innerLevel, "_tricksMu.Lock()")
			g.line(b, innerLevel, "defer _tricksMu.Unlock()")
		}
		savedInRoute, savedLockHeld := g.inRoute, g.lockHeld
		g.inRoute = false
		g.lockHeld = g.lockHeld || branchLock
		g.pushContext(errContext{kind: ctxTogether})
		err := g.statement(b, branch, innerLevel)
		g.popContext()
		g.inRoute, g.lockHeld = savedInRoute, savedLockHeld
		if err != nil {
			return err
		}
		g.line(b, innerLevel, "return nil")
		g.line(b, branchLevel, "}()")
		g.line(b, branchLevel, "if _tricksBranchErr != nil {")
		g.line(b, branchLevel+1, fmt.Sprintf("%s.Lock()", errMuVar))
		g.line(b, branchLevel+1, fmt.Sprintf("if %s == nil {", errVar))
		g.line(b, branchLevel+2, fmt.Sprintf("%s = _tricksBranchErr", errVar))
		g.line(b, branchLevel+1, "}")
		g.line(b, branchLevel+1, fmt.Sprintf("%s.Unlock()", errMuVar))
		g.line(b, branchLevel, "}")
		g.line(b, bodyLevel, "}()")
	}
	g.line(b, bodyLevel, fmt.Sprintf("%s.Wait()", waitVar))
	// Hand the recorded failure to the surrounding context: try
	// catches it, a task returns it, a route answers it, a
	// background block reports it.
	for _, line := range g.errorCheck(errVar, true) {
		g.line(b, bodyLevel, line)
	}
	g.line(b, level, "}")
	return nil
}

// sendStatement generates channel <- value, evaluating the value
// first and the channel second, as written.
func (g *generator) sendStatement(b *strings.Builder, s *parser.SendStatement, level int) error {
	value, err := g.compileExpr(s.Value)
	if err != nil {
		return err
	}
	channel, err := g.compileExpr(s.Channel)
	if err != nil {
		return err
	}
	value = g.saveIfNeeded(value, channel)
	code := value.code
	if channelType := g.info.ExprTypes[s.Channel]; channelType.Elem != nil {
		code = convert(code, g.info.ExprTypes[s.Value], *channelType.Elem)
	}
	channelCode := channel.code
	// A main-flow send whose value reads shared state locks
	// only while the value and channel are worked out, then
	// unlocks before the send waits for a receiver. Holding
	// the mutex across the send could deadlock against a
	// receiver that needs it. Inside a route, background or
	// together branch the surrounding lock already covers the
	// evaluation (and the send, which is the documented
	// whole-body locking limit).
	if g.info.StatementShared[s] && !g.lockHeld {
		g.needsSync = true
		g.line(b, level, "_tricksMu.Lock()")
		g.emitPrelude(b, level, value.prelude)
		g.emitPrelude(b, level, channel.prelude)
		valueTemp := g.temp()
		g.line(b, level, fmt.Sprintf("%s := %s", valueTemp, code))
		channelTemp := g.temp()
		g.line(b, level, fmt.Sprintf("%s := %s", channelTemp, channelCode))
		g.line(b, level, "_tricksMu.Unlock()")
		code, channelCode = valueTemp, channelTemp
	} else {
		g.emitPrelude(b, level, value.prelude)
		g.emitPrelude(b, level, channel.prelude)
	}
	g.line(b, level, fmt.Sprintf("%s <- %s", channelCode, code))
	return nil
}

// channelExpr generates make(chan T). Channels are unbuffered.
func (g *generator) channelExpr(e *parser.ChannelExpr) (compiled, error) {
	typ := g.info.ExprTypes[e]
	return compiled{
		code:       fmt.Sprintf("make(%s)", typ.GoType()),
		sideEffect: true,
	}, nil
}

// receiveExpr generates a receive into a temp, so the wait happens
// exactly where the expression sits in evaluation order.
func (g *generator) receiveExpr(e *parser.ReceiveExpr) (compiled, error) {
	channel, err := g.compileExpr(e.Channel)
	if err != nil {
		return compiled{}, err
	}
	temp := g.temp()
	prelude := append(channel.prelude,
		fmt.Sprintf("%s := <-%s", temp, channel.code))
	return compiled{code: temp, prelude: prelude, sideEffect: true}, nil
}
