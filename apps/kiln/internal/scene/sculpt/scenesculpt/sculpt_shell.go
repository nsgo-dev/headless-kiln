package scenesculpt

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// A blend group with surface: separate is left out of the sculpt's main fold and polygonized as shells of its own: one of the whole group's field (shells: group) or one of each member (shells: member), each over its own bounds at its own resolution. Overlapping thin parts, such as feathers, scales or layered cloth, then stay distinct closed surfaces however close they lie, where one field always welds them into one slab once they are closer than about two voxels.
//
// A shell is a SculptField sharing the sculpt's primitives, materials and bones, whose fold visits only its members and then every paint, and whose grid covers its members alone. A blend shell's fold also visits the main solid's primitives, as the fused group's would, and is cut to where its group's field is within the group's k (clipTo), so it is the fused surface around the group, meshed at the group's resolution, and meets the main solid where the fillet ends rather than along a crease. Everything that reads a field (Polygonize, Blend, the bone weights and the colour bake) works on it unchanged, and each vertex of the final mesh carries the tag of the surface it came from, so its colour, material and bone weights come from that surface's members.

// sculptMaxSmooth is the most Taubin iterations a group's smooth may ask for, -smooth's limit.
const SculptMaxSmooth = 50

// compileGroupSurface validates the surface, shells, resolution and smooth of the group g into cg; field names g's keys.
func CompileGroupSurface(cg *CompiledGroup, g *SculptGroup, field func(string) string) error {
	switch strings.ToLower(strings.TrimSpace(g.Surface)) {
	case "", "fused":
	case "separate":
		cg.Separate = true
	default:
		return SculptFieldErr(field("surface"), "unknown surface %q (want fused or separate)", g.Surface)
	}
	if cg.Separate && cg.Op != "union" {
		return SculptFieldErrFix(field("surface"), "drop surface: separate, or make the group a union", "a %s group cuts the sculpt's surface, so it cannot be a separate surface of its own", cg.Op)
	}
	needs := func(key string) error {
		return SculptFieldErrFix(field(key), "set surface: separate on the group, or drop "+key, "%s applies to a group's own shells, so it needs surface: separate", key)
	}
	switch strings.ToLower(strings.TrimSpace(g.Shells)) {
	case "", "group":
		if strings.TrimSpace(g.Shells) != "" && !cg.Separate {
			return needs("shells")
		}
	case "member":
		if !cg.Separate {
			return needs("shells")
		}
		cg.PerMember = true
	default:
		return SculptFieldErr(field("shells"), "unknown shells %q (want group or member)", g.Shells)
	}
	if g.Resolution != nil {
		if !cg.Separate {
			return needs("resolution")
		}
		if r := *g.Resolution; r < SculptMinResolution || r > SculptMaxResolution {
			return SculptFieldErr(field("resolution"), "must be between %d and %d, got %d", SculptMinResolution, SculptMaxResolution, r)
		}
		cg.Res, cg.ResKey = *g.Resolution, field("resolution")
	}
	if g.Blend {
		if !cg.Separate {
			return needs("blend")
		}
		cg.Blend = true
	}
	if g.Smooth != nil {
		if !cg.Separate {
			return needs("smooth")
		}
		if s := *g.Smooth; s < 0 || s > SculptMaxSmooth {
			return SculptFieldErr(field("smooth"), "must be between 0 and %d, got %d", SculptMaxSmooth, s)
		}
		cg.Smooth = *g.Smooth
	}
	return nil
}

// checkMainStart checks that the main solid, the primitives order visits, starts with a union, as the first primitive starts the sculpt: when the first primitive is in a separate group, the first one outside such groups starts it. noMain reports that order holds no solid primitive at all.
func CheckMainStart(prims []CompiledPrim, groups []CompiledGroup, order []int32, paths []string) (noMain bool, err error) {
	for _, i := range order {
		cp := &prims[i]
		switch {
		case cp.Op == "paint":
			continue
		case i == 0:
			// CompileSculpt has checked the first primitive and its group already.
		case cp.Group >= 0 && groups[cp.Group].Op != "union":
			g := &groups[cp.Group]
			return false, SculptFieldErr(loaderr.Path("groups", int(cp.Group), "op"), "group %q starts the main solid, as the primitives before it are in separate groups, so it must be a union, got %q", g.Name, g.Op)
		case cp.Group < 0 && cp.Op != "union":
			return false, SculptFieldErr(SubPath(paths[i], "op"), "the primitive starts the main solid, as the primitives before it are in separate groups, so it must be a union, got %q", cp.Op)
		}
		return false, nil
	}
	return true, nil
}

// shellBounds is the bounding box of the union primitives include accepts, and of their reflections when reflect is set and they mirror, each grown by its group's and the document's detail, which move the surface.
func ShellBounds(prims []CompiledPrim, groups []CompiledGroup, docDetail *CompiledDetail, include func(int32) bool, reflect bool) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := range prims {
		cp := &prims[i]
		if cp.Op != "union" || !include(int32(i)) {
			continue
		}
		plo, phi := PrimBounds(cp)
		if cp.Group >= 0 {
			if gd := groups[cp.Group].Detail; gd != nil {
				for c := range 3 {
					plo[c] -= gd.Amp
					phi[c] += gd.Amp
				}
			}
			if gdef := groups[cp.Group].Deform; gdef != nil {
				plo, phi = gdef.Bounds(plo, phi)
			}
		}
		if docDetail != nil && docDetail.Amp > 0 {
			for c := range 3 {
				plo[c] -= docDetail.Amp
				phi[c] += docDetail.Amp
			}
		}
		for c := range 3 {
			lo[c], hi[c] = math.Min(lo[c], plo[c]), math.Max(hi[c], phi[c])
		}
		if reflect && cp.MirrorAxis != "" {
			ax := AxisIdx(cp.MirrorAxis)
			lo[ax], hi[ax] = math.Min(lo[ax], -phi[ax]), math.Max(hi[ax], -plo[ax])
		}
	}
	return lo, hi
}

// sculptPiece is one extracted surface: the main solid (tag 0) or a shell (tag k for shell k-1), with an empty mesh when the shell extracted no surface.
type SculptPiece struct {
	Tag  int32 `json:"-" yaml:"-" xml:"-"`
	Mesh render3d.Mesh
	// Fixed is whether the mesh ships as it is, without smoothing or decimation: a lens of an eye is made of as many triangles as it needs.
	Fixed bool
	// Gridded is how many triangles a grid of the shell's resolution would take for a tube laid without one (CompiledPrim.Skin), 0 for any other surface.
	Gridded int
}

// withReflection is m followed by its mirror image across the plane through the origin normal to axis ax, wound outwards.
func WithReflection(m render3d.Mesh, ax int) render3d.Mesh {
	n := len(m.Positions)
	flip := func(v math3d.Vec3) math3d.Vec3 {
		switch ax {
		case 0:
			v.X = -v.X
		case 1:
			v.Y = -v.Y
		default:
			v.Z = -v.Z
		}
		return v
	}
	out := render3d.Mesh{Positions: slices.Grow(slices.Clone(m.Positions), n), Indices: slices.Grow(slices.Clone(m.Indices), len(m.Indices))}
	for _, p := range m.Positions {
		out.Positions = append(out.Positions, flip(p))
	}
	if len(m.Normals) == n {
		out.Normals = slices.Grow(slices.Clone(m.Normals), n)
		for _, nv := range m.Normals {
			out.Normals = append(out.Normals, flip(nv))
		}
	}
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		out.Indices = append(out.Indices, a+uint32(n), c+uint32(n), b+uint32(n))
	}
	return out
}

// mergePieces appends the pieces' meshes in order into one mesh, and returns each vertex's surface tag.
func MergePieces(pieces []SculptPiece) (render3d.Mesh, []int32) {
	var out render3d.Mesh
	var tags []int32
	for _, pc := range pieces {
		base := uint32(len(out.Positions))
		out.Positions = append(out.Positions, pc.Mesh.Positions...)
		out.Normals = append(out.Normals, pc.Mesh.Normals...)
		for _, i := range pc.Mesh.Indices {
			out.Indices = append(out.Indices, base+i)
		}
		for range pc.Mesh.Positions {
			tags = append(tags, pc.Tag)
		}
	}
	if len(out.Normals) != len(out.Positions) {
		out.Normals = nil
	}
	return out, tags
}

// SculptShellInfo reports one separate shell kiln sculpt extracted.
type SculptShellInfo struct {
	// Group names the separate group, and Member, for a group with shells: member, the field path of the member the shell is made of, with its name after its index when it has one.
	Group  string `json:"group"`
	Member string `json:"member,omitempty"`
	// Resolution and Voxel are the shell's own grid, SampledTriangles the triangles it extracted (0 when it extracted no surface), Triangles those it kept after decimation, and Area its extracted surface area in square metres, by which it shares the triangles budget.
	Resolution       int     `json:"resolution"`
	Voxel            float64 `json:"voxel"`
	SampledTriangles int     `json:"sampledTriangles"`
	Triangles        int     `json:"triangles"`
	Area             float64 `json:"area"`
	// field is the path sculpt-shell-empty goes on.
	Field string `json:"-" yaml:"-" xml:"-"`
}

// SculptSurfaceOptions are the smoothing and decimation kiln sculpt applies to the surfaces it extracts.
type SculptSurfaceOptions struct {
	// Smooth is the main solid's Taubin iterations (-smooth); a shell takes its group's smooth instead.
	Smooth int
	// DecimateRatio and TargetTriangles are the QEM budget of the whole mesh (-decimate, or -target-tris and the file's triangles); TargetTriangles is shared by the surfaces in proportion to their areas (shareTriangles).
	DecimateRatio   float32
	TargetTriangles int
}

// SculptSurfaces reports the surfaces BuildSculptShellScene extracted.
type SculptSurfaces struct {
	// SampledTriangles is the triangles every surface extracted together, Main the main solid's own counts (nil when every solid primitive is in a separate group), and Shells the separate shells in order.
	SampledTriangles int
	Main             *SculptSurfaceInfo
	Shells           []SculptShellInfo
	// Strays are the parts a triangles budget was too small for.
	Strays []SculptStray
	// Extraction is what dual contouring did across every surface, for kiln sculpt's featureVertices and SculptSharpDiagnostics.
	Extraction SculptExtraction
}

// SculptStray is a part that decimating the surface Tag to Target triangles would have lost: the point At lay By metres off what was left. Triangles is what the surface was given so that it stays, and Left how far off it still is, 0 when it stayed.
type SculptStray struct {
	Tag               int32
	At                [3]float64
	By, Left          float64
	Target, Triangles int
}

// SculptSurfaceInfo reports the main solid's surface of a sculpt with separate shells: the triangles it extracted and kept, and its extracted area in square metres.
type SculptSurfaceInfo struct {
	SampledTriangles int     `json:"sampledTriangles"`
	Triangles        int     `json:"triangles"`
	Area             float64 `json:"area"`
}

// sculptMinShellTriangles is the fewest triangles shareTriangles decimates a surface to, so a small shell keeps a recognisable closed shape however small its share.
const SculptMinShellTriangles = 32

// shareTriangles splits a triangles budget over surfaces that extracted tris triangles with the given weights: each takes the budget in proportion to its weight, whatever grid it was sampled at, a surface whose share is at least what it has keeps all of it and hands the rest to the others, and none is cut below sculptMinShellTriangles. A target of 0 keeps a surface as extracted, as does a budget of 0.
func ShareTriangles(budget int, tris []int, weights []float64) []int {
	targets := make([]int, len(tris))
	if budget <= 0 {
		return targets
	}
	active := make([]bool, len(tris))
	left := budget
	for k := range tris {
		active[k] = tris[k] > 0
	}
	for {
		var weight float64
		for k := range tris {
			if active[k] {
				weight += weights[k]
			}
		}
		// A surface whose share would keep it whole keeps it, and the budget it leaves goes round the others again.
		kept := false
		for k := range tris {
			if active[k] && (weight <= 0 || float64(left)*weights[k]/weight >= float64(tris[k])) {
				active[k], kept = false, true
				left -= tris[k]
			}
		}
		if !kept {
			for k := range tris {
				if active[k] {
					targets[k] = min(tris[k], max(SculptMinShellTriangles, int(float64(left)*weights[k]/weight)))
					if targets[k] >= tris[k] {
						targets[k] = 0
					}
				}
			}
			return targets
		}
	}
}

// meshArea is the surface area of m's triangles, summed in float64 in index order.
func MeshArea(m render3d.Mesh) float64 {
	var a float64
	for t := 0; t+2 < len(m.Indices); t += 3 {
		p0, p1, p2 := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
		u := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		v := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		a += 0.5 * Norm3(scenecore3.Cross3(u, v))
	}
	return a
}

// roundSig rounds v to six significant digits, as kiln sculpt reports a voxel.
func RoundSig(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 6, 64), 64)
	return r
}

// SculptShellDiagnostics warns, with sculpt-shell-empty on the group's line (or the member's, with shells: member), about every shell that extracted no surface: its members are cut away entirely or lie nowhere.
func SculptShellDiagnostics(file string, data []byte, shells []SculptShellInfo) []diag.Diagnostic {
	var out []diag.Diagnostic
	for _, s := range shells {
		if s.SampledTriangles > 0 {
			continue
		}
		line, col := SculptFindField(data, s.Field)
		what := fmt.Sprintf("the shell of group %q", s.Group)
		if s.Member != "" {
			what = fmt.Sprintf("the shell of %s in group %q", s.Member, s.Group)
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptShellEmpty,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    s.Field,
			Message:  fmt.Sprintf("%s extracts no surface at resolution %d, so the mesh has nothing of it", what, s.Resolution),
			Fix:      "check that the group's cuts do not remove its members entirely, or drop the group",
		})
	}
	return out
}
