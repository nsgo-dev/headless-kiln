package clitexpack

import (
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// sculptParts are the groups and primitives of the sculpt that the file at path is or was built of, by the names it gives them, up metres higher than it has them. A sculpt becomes one part whatever it is made of, and -at takes the names that stand in the file. They are nil for anything else and for a file that does not build, which the build reports.
func sculptParts(path string, vars clicore.ModelVars, up float64) []reviewPart {
	src := authoredSource(path)
	if !strings.HasSuffix(src, ".sculpt.yaml") {
		return nil
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return nil
	}
	doc, ds := sceneparams.ParseSculptVars(src, raw, vars.SceneVars())
	if diag.HasErrors(ds) {
		return nil
	}
	field, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		return nil
	}
	lift := math3d.Vec3{Y: float32(up)}
	var out []reviewPart
	for i := range field.Prims {
		cp := &field.Prims[i]
		p := reviewPart{}
		if name := field.Names[field.Srcs[i]]; name != "" {
			p.names = append(p.names, name)
		}
		if cp.Group >= 0 && cp.Op != "subtract" {
			p.names = append(p.names, field.Groups[cp.Group].Name)
		}
		if len(p.names) == 0 {
			continue
		}
		lo, hi := scenesculpt.PrimBounds(cp)
		p.box = math3d.AABB{Min: vec3Of(lo).Add(lift), Max: vec3Of(hi).Add(lift)}
		out = append(out, p)
		if cp.MirrorAxis != "" {
			ax := scenesculpt.AxisIdx(cp.MirrorAxis)
			lo[ax], hi[ax] = -hi[ax], -lo[ax]
			p.box = math3d.AABB{Min: vec3Of(lo).Add(lift), Max: vec3Of(hi).Add(lift)}
			out = append(out, p)
		}
	}
	return out
}

func vec3Of(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}
