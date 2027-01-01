package codegen

import (
	"strings"
	"testing"
)

// Regression: helpers that need no imports (tricksContains,
// tricksRemove, tricksHasKey) must not drag in an unused "os"
// import, which made valid programs fail Go compilation.
func TestConformanceHelpersDoNotImportOs(t *testing.T) {
	cases := map[string]string{
		"contains": "xs = [1, 2]\nif xs contains 1 and yes\n    say \"yes\"\n",
		"remove":   "xs = [1, 2]\nremove 9 from xs\nsay xs.length\n",
		"has key":  "m = [\"a\" = 1]\nif m contains \"a\"\n    say \"yes\"\n",
	}
	for name, source := range cases {
		out := generate(t, source)
		if strings.Contains(out, "\"os\"") {
			t.Errorf("%s: generated Go imports os but never uses it:\n%s", name, out)
		}
	}
}
