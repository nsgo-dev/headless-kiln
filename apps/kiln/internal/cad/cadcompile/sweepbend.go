package cadcompile

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// easeSweep is mesh, the sweep of prof along the smooth path, or where its rings cross in a bend tighter than it is thick, the sweep along that path with the bend eased as little as it takes. A path that would have to leave its own by more than the sweep is thick stays, and tight says what is wrong with it.
func easeSweep(mesh *cadcore.PolyMesh, prof []cadcore.Vec2, path []cadcore.Vec3, opts cadcore.SweepOptions) (eased *cadcore.PolyMesh, tight string) {
	reach := 0.0
	for _, p := range prof {
		reach = max(reach, math.Hypot(p.X, p.Y))
	}
	n := len(path)
	thick := make([]float64, n)
	for i := range thick {
		sc := 1.0
		switch {
		case len(opts.PathScales) == n:
			sc = max(opts.PathScales[i].X, opts.PathScales[i].Y)
		case !opts.Closed && opts.EndScale > 0:
			sc = 1 + (opts.EndScale-1)*float64(i)/float64(n-1)
		}
		thick[i] = reach * sc
	}
	bend := func(pts []cadcore.Vec3, i int) float64 {
		if !opts.Closed && (i == 0 || i == n-1) {
			return math.Inf(1)
		}
		a, b := pts[i].Sub(pts[(i+n-1)%n]), pts[(i+1)%n].Sub(pts[i])
		return (a.Len() + b.Len()) / 2 / max(math.Atan2(a.Cross(b).Len(), a.Dot(b)), 1e-12)
	}
	worst := 0
	for i := range path {
		if bend(path, i)/thick[i] < bend(path, worst)/thick[worst] {
			worst = i
		}
	}
	if bend(path, worst) >= 1.02*thick[worst] {
		return mesh, ""
	}
	if n, _ := mesh.SelfIntersections(); n == 0 {
		return mesh, ""
	}
	for _, room := range []float64{1.05, 1.2, 1.4} {
		pts := slices.Clone(path)
		near := true
		for range 4000 {
			calm := true
			for i := range pts {
				if bend(pts, i) < room*thick[i] {
					mid := pts[(i+n-1)%n].Lerp(pts[(i+1)%n], .5)
					pts[i], calm = pts[i].Lerp(mid, .5), false
					near = near && pts[i].Sub(path[i]).Len() <= thick[i]
				}
			}
			if calm || !near {
				break
			}
		}
		if !near {
			break
		}
		if m, err := cadcore.Sweep(prof, pts, opts); err == nil {
			if n, _ := m.SelfIntersections(); n == 0 {
				return m, ""
			}
		}
	}
	p := path[worst]
	return mesh, fmt.Sprintf("its path turns within a radius of %.3g near [%.4g, %.4g, %.4g], and it reaches %.3g from it: make it thinner there or spread the points of the bend", bend(path, worst), p.X, p.Y, p.Z, thick[worst])
}

// loftFold says which of a loft's sections it passes through itself at, or "" when no three neighbours do.
func loftFold(secs [][]cadcore.Vec3) string {
	crosses := func(secs [][]cadcore.Vec3) bool {
		m, err := cadcore.Loft(secs, false)
		if err != nil {
			return false
		}
		n, _ := m.SelfIntersections()
		return n > 0
	}
	for i := range len(secs) - 1 {
		if crosses(secs[i : i+2]) {
			return fmt.Sprintf("sections[%d] and sections[%d] cut into each other there: narrow the sections or move them apart", i, i+1)
		}
		if i+3 <= len(secs) && crosses(secs[i:i+3]) {
			return fmt.Sprintf("where it bends at sections[%d], its points on the inside of the bend reach past sections[%d] or sections[%d]: draw those points back until they lie short of both, narrow the sections there or spread them", i+1, i, i+2)
		}
	}
	return ""
}
