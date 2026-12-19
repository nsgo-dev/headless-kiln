package clidraw

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var ClothSeparateCommand = &cliassemble2.Command{
	Name:    "cloth-separate",
	Args:    "<file.scene.yaml>",
	Summary: "Move one cloth grid clear of other sheets at rest and write a new scene",
	Define:  defineClothSeparate,
}

type ClothSeparation struct {
	clicore.JSONResult
	Object      string         `json:"object"`
	Output      string         `json:"output"`
	Translation scenecore2.Vec `json:"translation"`
}

func defineClothSeparate(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	id := fs.String("object", "", "cloth object `id` to move with its pins")
	out := fs.String("o", "", "new `file.scene.yaml` next to the input")
	axis := fs.String("along", "auto", "world direction: auto, x, -x, y, -y, z or -z")
	gap := fs.Float64("gap", 0, "minimum projected clearance in `metres`; zero uses the sum of each pair's particle radii")
	jsonOut := fs.Bool("json", false, "write a JSON report to stdout")
	return func(args []string) error {
		if len(args) != 1 || *id == "" || !strings.HasSuffix(*out, ".scene.yaml") {
			return clicore.Usagef("cloth-separate needs one scene, -object and a new sibling -o file.scene.yaml")
		}
		src, err := filepath.Abs(args[0])
		if err != nil {
			return err
		}
		dest, err := filepath.Abs(*out)
		if err != nil {
			return err
		}
		if filepath.Dir(src) != filepath.Dir(dest) {
			return clicore.Usagef("write the new scene beside the original to preserve relative asset paths")
		}
		if *gap < 0 || math.IsNaN(*gap) || math.IsInf(*gap, 0) {
			return clicore.Usagef("-gap must be finite and nonnegative")
		}
		var dir cadcore.Vec3
		if *axis != "auto" {
			i := strings.Index("xyz", strings.TrimPrefix(*axis, "-"))
			if i < 0 || len(strings.TrimPrefix(*axis, "-")) != 1 {
				return clicore.Usagef("invalid -along %q", *axis)
			}
			dir.SetAxis(i, 1)
			if strings.HasPrefix(*axis, "-") {
				dir = dir.Neg()
			}
		}
		sc, ds, err := sceneclothedit1.Load(args[0], scenecore2.LoadOptions{})
		if err != nil {
			return err
		}
		rep := ClothSeparation{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cloth-separate", Diagnostics: ds}, Object: *id, Output: *out}
		if diag.HasErrors(ds) {
			return a.FinishReport(*jsonOut, &rep, &rep.JSONResult, nil)
		}
		delta, err := separateSheets(sc, *id, dir, *gap)
		if err != nil {
			return err
		}
		data := sc.Data
		if delta != (cadcore.Vec3{}) {
			data, err = sc.TranslateCloth(*id, math3d.Vec3{X: float32(delta.X), Y: float32(delta.Y), Z: float32(delta.Z)})
			if err != nil {
				return err
			}
		}
		verified, ds, err := sceneclothedit1.LoadBytes(*out, data, scenecore2.LoadOptions{})
		if err != nil {
			return err
		}
		rep.Diagnostics = ds
		if diag.HasErrors(ds) {
			return a.FinishReport(*jsonOut, &rep, &rep.JSONResult, nil)
		}
		residual, err := separateSheets(verified, *id, dir, *gap)
		if err != nil {
			return err
		}
		if residual != (cadcore.Vec3{}) {
			return fmt.Errorf("cloth %q still overlaps after rebuilding, check transform limits and scene scale", *id)
		}
		before := restGrid(sc.Built.Cloths[*id])
		after := restGrid(verified.Built.Cloths[*id])
		actual := after.corners[0].Sub(before.corners[0])
		if actual.Sub(delta).Len() > 1e-5*max(1, delta.Len()) {
			return fmt.Errorf("cloth %q was constrained away from the requested translation", *id)
		}
		f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(*out)
			return err
		}
		rep.Translation = clispatial.V6(actual)
		return a.FinishReport(*jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "%s moved by %s m, wrote %s\n", *id, clicore.FmtVec(rep.Translation), *out)
		})
	}
}

// A rest grid is a parallelogram in world space, including under a scaled or mirrored parent.
type restSheet struct {
	corners [4]cadcore.Vec3
	u, v, n cadcore.Vec3
	radius  float64
}

func restGrid(c *scenemodel.Cloth) restSheet {
	g := c.Grid
	at := func(col, row int) cadcore.Vec3 {
		p := c.SoftWorld.Particles[g.Index(col, row)].Pos
		return cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
	}
	s := restSheet{corners: [4]cadcore.Vec3{at(0, 0), at(g.Cols, 0), at(0, g.Rows), at(g.Cols, g.Rows)}, radius: float64(c.SoftWorld.Particles[g.Index(0, 0)].Radius)}
	s.u = s.corners[1].Sub(s.corners[0]).Norm()
	s.v = s.corners[2].Sub(s.corners[0]).Norm()
	s.n = s.u.Cross(s.v).Norm()
	return s
}

func (s restSheet) project(axis cadcore.Vec3) (float64, float64) {
	lo := s.corners[0].Dot(axis)
	hi := lo
	for _, p := range s.corners[1:] {
		d := p.Dot(axis)
		lo = min(lo, d)
		hi = max(hi, d)
	}
	return lo, hi
}

type sheetSlab struct {
	axis   cadcore.Vec3
	lo, hi float64
}

// Project the relative translation onto face normals, edge cross products and in-plane edge normals (needed for coplanar sheets).
func sheetSlabs(a, b restSheet, gap float64) []sheetSlab {
	if gap == 0 {
		gap = a.radius + b.radius
	}
	var slabs []sheetSlab
	for _, axis := range []cadcore.Vec3{a.n, b.n, a.u.Cross(b.u), a.u.Cross(b.v), a.v.Cross(b.u), a.v.Cross(b.v), a.n.Cross(a.u), a.n.Cross(a.v), b.n.Cross(b.u), b.n.Cross(b.v)} {
		if axis.LenSq() < 1e-16 {
			continue
		}
		axis = axis.Norm()
		al, ah := a.project(axis)
		bl, bh := b.project(axis)
		slabs = append(slabs, sheetSlab{axis, bl - ah - gap, bh - al + gap})
	}
	return slabs
}

// Each obstacle excludes one interval along a ray. Advance through their union so leaving one sheet never moves the grid into another.
func sheetTravel(obstacles [][]sheetSlab, dir cadcore.Vec3) float64 {
	var intervals [][2]float64
	for _, slabs := range obstacles {
		lo, hi := math.Inf(-1), math.Inf(1)
		for _, s := range slabs {
			k := s.axis.Dot(dir)
			if math.Abs(k) < 1e-12 {
				if s.lo >= 0 || s.hi <= 0 {
					hi = math.Inf(-1)
					break
				}
				continue
			}
			x, y := s.lo/k, s.hi/k
			lo = max(lo, min(x, y))
			hi = min(hi, max(x, y))
		}
		if lo < hi && hi > 0 {
			intervals = append(intervals, [2]float64{lo, hi})
		}
	}
	slices.SortFunc(intervals, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	d := 0.
	for _, span := range intervals {
		if span[0] >= d {
			break
		}
		if d < span[1] {
			d = span[1] + 1e-6*max(1, span[1])
		}
	}
	return d
}

func separateSheets(sc *sceneclothedit1.Scene, id string, dir cadcore.Vec3, gap float64) (cadcore.Vec3, error) {
	c := sc.Built.Cloths[id]
	if c == nil {
		return cadcore.Vec3{}, fmt.Errorf("no cloth3d object %q", id)
	}
	a := restGrid(c)
	var obstacles [][]sheetSlab
	var dirs []cadcore.Vec3
	seen := map[cadcore.Vec3]bool{}
	if dir != (cadcore.Vec3{}) {
		dirs = append(dirs, dir)
	}
	for _, other := range sc.Built.ClothList {
		if c == other {
			continue
		}
		slabs := sheetSlabs(a, restGrid(other), gap)
		if len(slabs) == 0 {
			return cadcore.Vec3{}, fmt.Errorf("degenerate rest grids %q and %q", id, other.Object)
		}
		obstacles = append(obstacles, slabs)
		if dir != (cadcore.Vec3{}) {
			continue
		}
		overlapping := true
		for _, s := range slabs {
			if s.lo >= 0 || s.hi <= 0 {
				overlapping = false
				break
			}
		}
		if overlapping {
			for _, s := range slabs {
				if !seen[s.axis] {
					dirs = append(dirs, s.axis, s.axis.Neg())
					seen[s.axis], seen[s.axis.Neg()] = true, true
				}
			}
		}
	}
	if len(dirs) == 0 {
		return cadcore.Vec3{}, nil
	}
	best := math.Inf(1)
	var delta cadcore.Vec3
	for _, axis := range dirs {
		if dist := sheetTravel(obstacles, axis); dist < best {
			best = dist
			delta = axis.Scale(dist)
		}
	}
	if math.IsInf(best, 0) || best > math.MaxFloat32 {
		return cadcore.Vec3{}, fmt.Errorf("no finite separation for cloth %q", id)
	}
	return delta, nil
}
