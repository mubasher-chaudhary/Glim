package codegen

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Glim/internal/parser"
)

// concurrencyStatement is replaced with real generation in the
// concurrency step; until then it fails loudly instead of
// generating wrong code.
func (g *generator) concurrencyStatement(b *strings.Builder, stmt parser.Statement, level int) error {
	return fmt.Errorf("glim: background, together and channels are recognised but not implemented yet")
}
