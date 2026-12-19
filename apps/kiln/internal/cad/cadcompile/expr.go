package cadcompile

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// EvalExpr deterministically evaluates an arithmetic expression over vars with the functions and constants of package expr.
func EvalExpr(src string, vars map[string]float64) (float64, error) {
	return expr.Eval(src, vars, nil)
}
