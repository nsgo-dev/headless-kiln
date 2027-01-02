package smokesim

import (
	"os"
	"strconv"
	"strings"
)

const meshSkin = 1

var (
	patchCells = knob("cells", 3)
	patchRate  = knob("rate", 5)
	patchDepth = knob("depth", 0.7)
	rimWidth   = knob("rim", 0.5)
	rimRough   = knob("rough", 1.2)
	smokePatch = knob("spatch", 0.7)
	smokeRim   = knob("srim", 0.5)
	smokeDepth = knob("sdepth", 1)
	meshPatch  = knob("mpatch", 0.9)
	ragged     = knob("ragged", 0.3)
)

func knob(name string, v float64) float64 {
	for _, f := range strings.Split(os.Getenv("KILN_FIRE"), ",") {
		if k, x, ok := strings.Cut(f, "="); ok && k == name {
			v, _ = strconv.ParseFloat(x, 64)
		}
	}
	return v
}
