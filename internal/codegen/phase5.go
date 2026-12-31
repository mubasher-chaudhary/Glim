// Phase 5 code generation (spec 3.10, 4.1): web routes and
// concurrency. Step 1 of the phase is the parser; this file holds
// the not-yet guard so a Phase 5 statement can never reach the
// generator silently. Web generation and concurrency generation
// replace the guard in later steps.
package codegen

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Glim/internal/parser"
)

func (g *generator) phase5Statement(b *strings.Builder, stmt parser.Statement, level int) (bool, error) {
	switch stmt.(type) {
	case *parser.RouteStatement, *parser.StartStatement, *parser.ServeStatement,
		*parser.BeforeStatement, *parser.RedirectStatement,
		*parser.BackgroundStatement, *parser.TogetherStatement, *parser.SendStatement:
		return true, fmt.Errorf("glim: this web and concurrency form is recognised but not implemented yet")
	}
	return false, nil
}
