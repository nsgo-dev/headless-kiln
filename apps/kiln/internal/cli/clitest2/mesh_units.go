package clitest2

import (
	"math"
)

func Near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }
