// Phase 5 checking (spec 3.10, 4.1): web routes and concurrency.
// Step 1 of the phase is the parser; this file holds the friendly
// not-yet guards so a route or a background block is reported in
// plain words instead of reaching the code generator. The full
// checker replaces the guards in the next step.
package checker

import (
	"fmt"

	"github.com/mubasher-chaudhary/Glim/internal/parser"
)

// checkPhase5Statement guards the Phase 5 statements. It reports
// handled=false for statements the earlier phases own.
func (c *checker) checkPhase5Statement(stmt parser.Statement, s *scope) (bool, error) {
	switch st := stmt.(type) {
	case *parser.RouteStatement:
		return true, c.webNotYet(st.Line, st.Column, st.Method+" \""+st.Path+"\"")
	case *parser.StartStatement:
		return true, c.webNotYet(st.Line, st.Column, "start")
	case *parser.ServeStatement:
		return true, c.webNotYet(st.Line, st.Column, "serve folder")
	case *parser.BeforeStatement:
		return true, c.webNotYet(st.Line, st.Column, "before every request")
	case *parser.RedirectStatement:
		return true, c.webNotYet(st.Line, st.Column, "redirect")
	case *parser.BackgroundStatement:
		return true, c.notYet(st.Line, st.Column, "background")
	case *parser.TogetherStatement:
		return true, c.notYet(st.Line, st.Column, "together")
	case *parser.SendStatement:
		return true, c.notYet(st.Line, st.Column, "send to a channel")
	}
	return false, nil
}

// webNotYet asks for the use web line first, exactly like the
// module phrases, then reports the web module as not implemented.
func (c *checker) webNotYet(line, column int, what string) error {
	if !c.fileUses[c.file]["web"] {
		return c.errorAt(line, column,
			fmt.Sprintf("%s needs the web module, which %s does not use yet.", what, c.file),
			fmt.Sprintf("Add use web at the very top of %s. Each file that uses a module needs its own use line.", c.file))
	}
	return c.errorAt(line, column,
		fmt.Sprintf("%s is recognised, but the web module is not implemented yet; it arrives in the web phase.", what),
		"The use web line is correct. For now, remove this line or keep it ready for that phase.")
}

func (c *checker) notYet(line, column int, what string) error {
	return c.errorAt(line, column,
		fmt.Sprintf("%s is recognised, but it is not implemented yet; it arrives in the web and concurrency phase.", what),
		"For now, remove this line or keep it ready for that phase.")
}

// checkPhase5Expr guards the Phase 5 expressions.
func (c *checker) checkPhase5Expr(expr parser.Expression, s *scope) (exprResult, error) {
	line, column := posOf(expr)
	switch expr.(type) {
	case *parser.ChannelExpr:
		return exprResult{}, c.notYet(line, column, "channel of")
	case *parser.ReceiveExpr:
		return exprResult{}, c.notYet(line, column, "receive from")
	case *parser.WebHelperExpr:
		return exprResult{}, c.webNotYet(line, column, "this request helper")
	}
	return exprResult{}, fmt.Errorf("glim bug: unknown phase 5 expression %T", expr)
}

// checkGiveForm guards the route give forms (give json, give html,
// give value, status 201) until routes are checked.
func (c *checker) checkGiveForm(st *parser.GiveStatement) error {
	if st.Format != "" || st.Status != 0 {
		return c.notYet(st.Line, st.Column, "this give form")
	}
	return nil
}
