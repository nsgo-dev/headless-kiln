package clitest1

import (
	"flag"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// update rewrites the goldens under testdata/golden. It is the package's one -update flag; every golden test in package cli reads it.
var Update = flag.Bool("update", false, "rewrite the goldens in testdata/golden")

// Tolerances of the example goldens: poses carry the cross-architecture guarantee at 1e-4; the tiny renders follow the render package's tolerant pixel policy.
const PoseTol = 1e-4

var PixelTolerance = gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005}
