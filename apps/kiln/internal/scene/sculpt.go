package scene

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SculptDoc describes a declarative SDF / Metaball smooth-blend organic sculpt.
type SculptDoc struct {
	Version    int               `yaml:"version"`
	Name       string            `yaml:"name"`
	Resolution int               `yaml:"resolution"` // voxel resolution along longest axis (default 48, 16..160)
	Smoothness float64           `yaml:"smoothness"` // default polynomial smooth-blend radius k (metres)
	Mirror     string            `yaml:"mirror"`     // optional "", "x", "y", or "z"
	Color      string            `yaml:"color"`      // optional hex #rrggbb base color
	Roughness  *float64          `yaml:"roughness"`  // optional 0..1
	Metallic   *float64          `yaml:"metallic"`   // optional 0..1
	Primitives []SculptPrimitive `yaml:"primitives"`
}

// SculptPrimitive is one signed-distance primitive combined into a SculptDoc.
type SculptPrimitive struct {
	Shape      string     `yaml:"shape"`      // sphere, ellipsoid, capsule, box, torus
	Op         string     `yaml:"op"`         // union (default), subtract, intersect
	K          *float64   `yaml:"k"`          // smooth blend radius (metres); nil uses doc Smoothness
	Pos        [3]float64 `yaml:"pos"`        // center for sphere/ellipsoid/box/torus
	Radius     float64    `yaml:"radius"`     // sphere/capsule/torus major radius
	RadiusB    float64    `yaml:"radiusB"`    // optional end radius for tapered capsule (0 uses Radius)
	TubeRadius float64    `yaml:"tubeRadius"` // torus minor radius
	Radii      [3]float64 `yaml:"radii"`      // ellipsoid half-axes
	Size       [3]float64 `yaml:"size"`       // box full dimensions
	Round      float64    `yaml:"round"`      // optional box rounding bevel radius
	A          [3]float64 `yaml:"a"`          // capsule start point
	B          [3]float64 `yaml:"b"`          // capsule end point
	Mirror     *bool      `yaml:"mirror"`     // override doc mirror for this primitive
}

type compiledPrim struct {
	shape      string
	op         string
	k          float64
	pos        [3]float64
	a, b       [3]float64
	r1, r2     float64
	radii      [3]float64
	halfSize   [3]float64
	round      float64
	mirrorAxis string
}

// BuildSculptMesh evaluates doc's smooth-blended signed distance field on a padded voxel grid and extracts a watertight, outward-wound, analytical-normal triangle mesh via Surface Nets.
func BuildSculptMesh(doc *SculptDoc, resOverride int) (render3d.Mesh, math3d.AABB, error) {
	if doc == nil || len(doc.Primitives) == 0 {
		return render3d.Mesh{}, math3d.AABB{}, errors.New("sculpt document has no primitives")
	}
	res := doc.Resolution
	if resOverride > 0 {
		res = resOverride
	}
	if res == 0 {
		res = 48
	}
	if res < 12 || res > 160 {
		return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("resolution must be between 12 and 160, got %d", res)
	}
	docMirror := strings.ToLower(strings.TrimSpace(doc.Mirror))
	if docMirror != "" && docMirror != "x" && docMirror != "y" && docMirror != "z" {
		return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("mirror must be x, y or z, got %q", doc.Mirror)
	}
	defaultK := doc.Smoothness
	if defaultK < 0 {
		return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("smoothness must be non-negative, got %v", defaultK)
	}

	prims := make([]compiledPrim, 0, len(doc.Primitives))
	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	maxK := defaultK

	expandBounds := func(lo, hi [3]float64) {
		for k := range 3 {
			if lo[k] < minB[k] {
				minB[k] = lo[k]
			}
			if hi[k] > maxB[k] {
				maxB[k] = hi[k]
			}
		}
	}

	for i, p := range doc.Primitives {
		sh := strings.ToLower(strings.TrimSpace(p.Shape))
		op := strings.ToLower(strings.TrimSpace(p.Op))
		if op == "" {
			op = "union"
		}
		if op != "union" && op != "subtract" && op != "intersect" {
			return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: unknown op %q (want union, subtract or intersect)", i, p.Op)
		}
		kVal := defaultK
		if p.K != nil {
			if *p.K < 0 {
				return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: k must be non-negative", i)
			}
			kVal = *p.K
		}
		if kVal > maxK {
			maxK = kVal
		}
		mAxis := docMirror
		if p.Mirror != nil && !*p.Mirror {
			mAxis = ""
		}

		cp := compiledPrim{shape: sh, op: op, k: kVal, pos: p.Pos, mirrorAxis: mAxis}
		var lo, hi [3]float64
		switch sh {
		case "sphere":
			if p.Radius <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: sphere radius must be positive", i)
			}
			cp.r1 = p.Radius
			for c := range 3 {
				lo[c], hi[c] = p.Pos[c]-p.Radius, p.Pos[c]+p.Radius
			}
		case "ellipsoid":
			if p.Radii[0] <= 0 || p.Radii[1] <= 0 || p.Radii[2] <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: ellipsoid radii must be positive", i)
			}
			cp.radii = p.Radii
			for c := range 3 {
				lo[c], hi[c] = p.Pos[c]-p.Radii[c], p.Pos[c]+p.Radii[c]
			}
		case "capsule":
			if p.Radius <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: capsule radius must be positive", i)
			}
			r2 := p.RadiusB
			if r2 <= 0 {
				r2 = p.Radius
			}
			cp.a, cp.b, cp.r1, cp.r2 = p.A, p.B, p.Radius, r2
			rMax := math.Max(p.Radius, r2)
			for c := range 3 {
				lo[c] = math.Min(p.A[c], p.B[c]) - rMax
				hi[c] = math.Max(p.A[c], p.B[c]) + rMax
			}
		case "box":
			if p.Size[0] <= 0 || p.Size[1] <= 0 || p.Size[2] <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: box size must be positive", i)
			}
			cp.halfSize = [3]float64{p.Size[0] * 0.5, p.Size[1] * 0.5, p.Size[2] * 0.5}
			cp.round = math.Max(0, p.Round)
			for c := range 3 {
				lo[c] = p.Pos[c] - cp.halfSize[c] - cp.round
				hi[c] = p.Pos[c] + cp.halfSize[c] + cp.round
			}
		case "torus":
			if p.Radius <= 0 || p.TubeRadius <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: torus radius and tubeRadius must be positive", i)
			}
			cp.r1, cp.r2 = p.Radius, p.TubeRadius
			extXZ := p.Radius + p.TubeRadius
			lo = [3]float64{p.Pos[0] - extXZ, p.Pos[1] - p.TubeRadius, p.Pos[2] - extXZ}
			hi = [3]float64{p.Pos[0] + extXZ, p.Pos[1] + p.TubeRadius, p.Pos[2] + extXZ}
		default:
			return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("primitives[%d]: unknown shape %q (want sphere, ellipsoid, capsule, box or torus)", i, p.Shape)
		}

		if op == "union" {
			expandBounds(lo, hi)
			if mAxis != "" {
				mlo, mhi := lo, hi
				ax := axisIdx(mAxis)
				mlo[ax], mhi[ax] = -hi[ax], -lo[ax]
				expandBounds(mlo, mhi)
			}
		}
		prims = append(prims, cp)
	}
	if math.IsInf(minB[0], 1) {
		return render3d.Mesh{}, math3d.AABB{}, errors.New("sculpt must have at least one union primitive")
	}

	// Pad bounds generously for smooth blends and 2 exterior voxel shells so the mesh is strictly closed.
	span := [3]float64{maxB[0] - minB[0], maxB[1] - minB[1], maxB[2] - minB[2]}
	maxSpan := math.Max(span[0], math.Max(span[1], span[2]))
	pad := math.Max(maxK*0.75, maxSpan*0.08) + maxSpan/float64(res)*2.5
	for c := range 3 {
		minB[c] -= pad
		maxB[c] += pad
		span[c] = maxB[c] - minB[c]
	}
	maxSpan = math.Max(span[0], math.Max(span[1], span[2]))
	voxel := maxSpan / float64(res)

	nx := max(4, int(math.Ceil(span[0]/voxel)))
	ny := max(4, int(math.Ceil(span[1]/voxel)))
	nz := max(4, int(math.Ceil(span[2]/voxel)))

	evalSDF := func(x, y, z float64) float64 {
		d := 1e9
		for i := range prims {
			cp := &prims[i]
			dp := evalPrim(cp, x, y, z)
			if cp.mirrorAxis != "" {
				mx, my, mz := x, y, z
				switch cp.mirrorAxis {
				case "x":
					mx = -x
				case "y":
					my = -y
				case "z":
					mz = -z
				}
				dm := evalPrim(cp, mx, my, mz)
				dp = smin(dp, dm, cp.k)
			}
			if i == 0 {
				d = dp
				continue
			}
			switch cp.op {
			case "subtract":
				d = smax(d, -dp, cp.k)
			case "intersect":
				d = smax(d, dp, cp.k)
			default:
				d = smin(d, dp, cp.k)
			}
		}
		return d
	}

	// Sample scalar field on (nx+1)*(ny+1)*(nz+1) corners.
	sx, sy, sz := nx+1, ny+1, nz+1
	field := make([]float64, sx*sy*sz)
	fIdx := func(x, y, z int) int { return (z*sy+y)*sx + x }
	for z := range sz {
		wz := minB[2] + float64(z)*voxel
		for y := range sy {
			wy := minB[1] + float64(y)*voxel
			base := (z*sy + y) * sx
			for x := range sx {
				wx := minB[0] + float64(x)*voxel
				field[base+x] = evalSDF(wx, wy, wz)
			}
		}
	}

	// Eliminate 2x2 checkerboard sign faces so every dual quad edge has manifold incidence == 2 (guaranteeing watertightness).
	resolveCheckerboard := func(i0, i1, i2, i3 int) bool {
		s0, s1, s2, s3 := field[i0] < 0, field[i1] < 0, field[i2] < 0, field[i3] < 0
		if s0 != s3 || s1 != s2 || s0 == s1 {
			return false
		}
		idxs := [4]int{i0, i1, i2, i3}
		best := idxs[0]
		bestAbs := math.Abs(field[best])
		for _, id := range idxs[1:] {
			if a := math.Abs(field[id]); a < bestAbs {
				best, bestAbs = id, a
			}
		}
		if field[best] < 0 {
			field[best] = 1e-6
		} else {
			field[best] = -1e-6
		}
		return true
	}
	for range 4 {
		changed := false
		for z := range nz {
			for y := range ny {
				for x := range sx {
					if resolveCheckerboard(fIdx(x, y, z), fIdx(x, y+1, z), fIdx(x, y, z+1), fIdx(x, y+1, z+1)) {
						changed = true
					}
				}
			}
		}
		for z := range nz {
			for y := range sy {
				for x := range nx {
					if resolveCheckerboard(fIdx(x, y, z), fIdx(x+1, y, z), fIdx(x, y, z+1), fIdx(x+1, y, z+1)) {
						changed = true
					}
				}
			}
		}
		for z := range sz {
			for y := range ny {
				for x := range nx {
					if resolveCheckerboard(fIdx(x, y, z), fIdx(x+1, y, z), fIdx(x, y+1, z), fIdx(x+1, y+1, z)) {
						changed = true
					}
				}
			}
		}
		if !changed {
			break
		}
	}

	// Surface Nets pass 1: place one vertex inside every sign-changing cell and project onto f=0.
	cIdx := func(x, y, z int) int { return (z*ny+y)*nx + x }
	cellVert := make([]int32, nx*ny*nz)
	for i := range cellVert {
		cellVert[i] = -1
	}

	cubeEdges := [12][2][3]int{
		{{0, 0, 0}, {1, 0, 0}}, {{0, 1, 0}, {1, 1, 0}}, {{0, 0, 1}, {1, 0, 1}}, {{0, 1, 1}, {1, 1, 1}},
		{{0, 0, 0}, {0, 1, 0}}, {{1, 0, 0}, {1, 1, 0}}, {{0, 0, 1}, {0, 1, 1}}, {{1, 0, 1}, {1, 1, 1}},
		{{0, 0, 0}, {0, 0, 1}}, {{1, 0, 0}, {1, 0, 1}}, {{0, 1, 0}, {0, 1, 1}}, {{1, 1, 0}, {1, 1, 1}},
	}

	var positions []math3d.Vec3
	var normals []math3d.Vec3
	gradEps := voxel * 0.25

	for z := range nz {
		for y := range ny {
			for x := range nx {
				var cval [2][2][2]float64
				neg, pos := 0, 0
				for dz := range 2 {
					for dy := range 2 {
						for dx := range 2 {
							v := field[fIdx(x+dx, y+dy, z+dz)]
							cval[dx][dy][dz] = v
							if v < 0 {
								neg++
							} else {
								pos++
							}
						}
					}
				}
				if neg == 0 || pos == 0 {
					continue
				}
				var sumX, sumY, sumZ float64
				crossings := 0
				for _, e := range cubeEdges {
					a, b := e[0], e[1]
					va := cval[a[0]][a[1]][a[2]]
					vb := cval[b[0]][b[1]][b[2]]
					if (va < 0) == (vb < 0) {
						continue
					}
					t := va / (va - vb)
					sumX += float64(a[0]) + t*float64(b[0]-a[0])
					sumY += float64(a[1]) + t*float64(b[1]-a[1])
					sumZ += float64(a[2]) + t*float64(b[2]-a[2])
					crossings++
				}
				if crossings == 0 {
					continue
				}
				invC := 1.0 / float64(crossings)
				px := minB[0] + (float64(x)+sumX*invC)*voxel
				py := minB[1] + (float64(y)+sumY*invC)*voxel
				pz := minB[2] + (float64(z)+sumZ*invC)*voxel

				// Project onto exact zero-isosurface with 2 Newton steps, staying strictly inside the cell so adjacent cell vertices never weld and pinch.
				inset := voxel * 0.05
				loX, hiX := minB[0]+float64(x)*voxel+inset, minB[0]+float64(x+1)*voxel-inset
				loY, hiY := minB[1]+float64(y)*voxel+inset, minB[1]+float64(y+1)*voxel-inset
				loZ, hiZ := minB[2]+float64(z)*voxel+inset, minB[2]+float64(z+1)*voxel-inset
				var gx, gy, gz float64
				for range 2 {
					fv := evalSDF(px, py, pz)
					gx = (evalSDF(px+gradEps, py, pz) - evalSDF(px-gradEps, py, pz)) / (2 * gradEps)
					gy = (evalSDF(px, py+gradEps, pz) - evalSDF(px, py-gradEps, pz)) / (2 * gradEps)
					gz = (evalSDF(px, py, pz+gradEps) - evalSDF(px, py, pz-gradEps)) / (2 * gradEps)
					g2 := gx*gx + gy*gy + gz*gz
					if g2 < 1e-12 {
						break
					}
					step := fv / g2
					px = clampF64(px-gx*step, loX, hiX)
					py = clampF64(py-gy*step, loY, hiY)
					pz = clampF64(pz-gz*step, loZ, hiZ)
				}
				// Final analytical gradient normal at projected point.
				gx = evalSDF(px+gradEps, py, pz) - evalSDF(px-gradEps, py, pz)
				gy = evalSDF(px, py+gradEps, pz) - evalSDF(px, py-gradEps, pz)
				gz = evalSDF(px, py, pz+gradEps) - evalSDF(px, py, pz-gradEps)
				n := math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz)}
				if n.LenSq() > 1e-12 {
					n = n.Norm()
				} else {
					n = math3d.Vec3{Y: 1}
				}
				cellVert[cIdx(x, y, z)] = int32(len(positions))
				positions = append(positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
				normals = append(normals, n)
			}
		}
	}
	if len(positions) < 4 {
		return render3d.Mesh{}, math3d.AABB{}, errors.New("sculpt produced empty surface (primitives may be too small for resolution)")
	}

	// Surface Nets pass 2: emit one outward-oriented quad (2 triangles) per sign-changing interior grid edge.
	var indices []uint32
	emitQuad := func(v0, v1, v2, v3 int32, flip bool) {
		if v0 < 0 || v1 < 0 || v2 < 0 || v3 < 0 {
			return
		}
		if flip {
			v1, v3 = v3, v1
		}
		// Split quad along shorter diagonal for better triangle quality.
		d02 := positions[v0].Sub(positions[v2]).LenSq()
		d13 := positions[v1].Sub(positions[v3]).LenSq()
		if d02 <= d13 {
			indices = append(indices, uint32(v0), uint32(v1), uint32(v2), uint32(v0), uint32(v2), uint32(v3))
		} else {
			indices = append(indices, uint32(v0), uint32(v1), uint32(v3), uint32(v1), uint32(v2), uint32(v3))
		}
	}

	// X-aligned edges (x -> x+1) shared by 4 cells around (y-1..y, z-1..z).
	for z := 1; z < nz; z++ {
		for y := 1; y < ny; y++ {
			for x := 0; x < nx; x++ {
				va := field[fIdx(x, y, z)]
				vb := field[fIdx(x+1, y, z)]
				if (va < 0) == (vb < 0) {
					continue
				}
				emitQuad(
					cellVert[cIdx(x, y-1, z-1)],
					cellVert[cIdx(x, y, z-1)],
					cellVert[cIdx(x, y, z)],
					cellVert[cIdx(x, y-1, z)],
					va >= 0, // if va < 0 && vb >= 0, outward is +X -> (c0,c1,c2,c3); else flip
				)
			}
		}
	}
	// Y-aligned edges (y -> y+1) shared by 4 cells around (x-1..x, z-1..z).
	for z := 1; z < nz; z++ {
		for y := 0; y < ny; y++ {
			for x := 1; x < nx; x++ {
				va := field[fIdx(x, y, z)]
				vb := field[fIdx(x, y+1, z)]
				if (va < 0) == (vb < 0) {
					continue
				}
				emitQuad(
					cellVert[cIdx(x-1, y, z-1)],
					cellVert[cIdx(x-1, y, z)],
					cellVert[cIdx(x, y, z)],
					cellVert[cIdx(x, y, z-1)],
					va >= 0,
				)
			}
		}
	}
	// Z-aligned edges (z -> z+1) shared by 4 cells around (x-1..x, y-1..y).
	for z := 0; z < nz; z++ {
		for y := 1; y < ny; y++ {
			for x := 1; x < nx; x++ {
				va := field[fIdx(x, y, z)]
				vb := field[fIdx(x, y, z+1)]
				if (va < 0) == (vb < 0) {
					continue
				}
				emitQuad(
					cellVert[cIdx(x-1, y-1, z)],
					cellVert[cIdx(x, y-1, z)],
					cellVert[cIdx(x, y, z)],
					cellVert[cIdx(x-1, y, z)],
					va >= 0,
				)
			}
		}
	}

	if len(indices) < 3 {
		return render3d.Mesh{}, math3d.AABB{}, errors.New("sculpt produced zero triangles")
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
	return mesh, mesh.Bounds(), nil
}

// WrapSculptAsScene wraps a generated sculpt mesh as a minimal built *Scene so kiln's mesh modifiers (smooth, decimate, unwrap-uv, ground, center), topology analyzer, and GLB/OBJ/STL exporters work seamlessly on it.
func WrapSculptAsScene(name string, mesh render3d.Mesh, mat scenemodel.Material) *Scene {
	if name == "" {
		name = "sculpt"
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts: []scenemodel.Part{{
			Mesh:       mesh,
			MeshID:     1,
			Material:   mat,
			MaterialID: 1,
		}},
	}
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{name: n}
	return &Scene{Path: name + ".sculpt.yaml", Built: b}
}

func axisIdx(ax string) int {
	switch ax {
	case "x":
		return 0
	case "y":
		return 1
	default:
		return 2
	}
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Polynomial smooth minimum (Inigo Quilez smin).
func smin(a, b, k float64) float64 {
	if k <= 1e-6 {
		return math.Min(a, b)
	}
	h := math.Max(k-math.Abs(a-b), 0) / k
	return math.Min(a, b) - h*h*k*0.25
}

func smax(a, b, k float64) float64 {
	return -smin(-a, -b, k)
}

func evalPrim(p *compiledPrim, x, y, z float64) float64 {
	switch p.shape {
	case "sphere":
		dx, dy, dz := x-p.pos[0], y-p.pos[1], z-p.pos[2]
		return math.Sqrt(dx*dx+dy*dy+dz*dz) - p.r1
	case "ellipsoid":
		px, py, pz := x-p.pos[0], y-p.pos[1], z-p.pos[2]
		rx, ry, rz := p.radii[0], p.radii[1], p.radii[2]
		k0 := math.Sqrt((px/rx)*(px/rx) + (py/ry)*(py/ry) + (pz/rz)*(pz/rz))
		if k0 < 1e-9 {
			return -math.Min(rx, math.Min(ry, rz))
		}
		k1 := math.Sqrt((px/(rx*rx))*(px/(rx*rx)) + (py/(ry*ry))*(py/(ry*ry)) + (pz/(rz*rz))*(pz/(rz*rz)))
		return k0 * (k0 - 1.0) / k1
	case "capsule":
		pax, pay, paz := x-p.a[0], y-p.a[1], z-p.a[2]
		bax, bay, baz := p.b[0]-p.a[0], p.b[1]-p.a[1], p.b[2]-p.a[2]
		b2 := bax*bax + bay*bay + baz*baz
		h := 0.0
		if b2 > 1e-12 {
			h = clampF64((pax*bax+pay*bay+paz*baz)/b2, 0, 1)
		}
		dx, dy, dz := pax-bax*h, pay-bay*h, paz-baz*h
		r := p.r1 + (p.r2-p.r1)*h
		return math.Sqrt(dx*dx+dy*dy+dz*dz) - r
	case "box":
		qx := math.Abs(x-p.pos[0]) - p.halfSize[0]
		qy := math.Abs(y-p.pos[1]) - p.halfSize[1]
		qz := math.Abs(z-p.pos[2]) - p.halfSize[2]
		ox, oy, oz := math.Max(qx, 0), math.Max(qy, 0), math.Max(qz, 0)
		return math.Sqrt(ox*ox+oy*oy+oz*oz) + math.Min(math.Max(qx, math.Max(qy, qz)), 0) - p.round
	case "torus":
		px, py, pz := x-p.pos[0], y-p.pos[1], z-p.pos[2]
		qx := math.Sqrt(px*px+pz*pz) - p.r1
		return math.Sqrt(qx*qx+py*py) - p.r2
	default:
		return 1e9
	}
}
