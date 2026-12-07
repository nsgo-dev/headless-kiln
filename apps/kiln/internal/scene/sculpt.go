package scene

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// SculptVersion is the only *.sculpt.yaml format version kiln reads.
const SculptVersion = 1

// SculptDoc describes a declarative SDF / Metaball smooth-blend organic sculpt, the kiln-only *.sculpt.yaml format documented in docs/authoring.md.
type SculptDoc struct {
	Version    int               `yaml:"version"`
	Name       string            `yaml:"name"`
	Resolution int               `yaml:"resolution"` // voxel resolution along longest axis (default 48, 12..160)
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

// SculptFieldError is a problem with the sculpt document's value at Field, a loaderr path such as "primitives[2].radius" ("" for the whole document).
type SculptFieldError struct {
	Field string
	Msg   string
}

func (e *SculptFieldError) Error() string {
	if e.Field == "" {
		return e.Msg
	}
	return e.Field + ": " + e.Msg
}

func sculptFieldErr(field, format string, args ...any) error {
	return &SculptFieldError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

// checkFinite reports the first NaN or infinite value of field, so a bad number names its key instead of surfacing later as an empty surface or a missing union.
func checkFinite(field string, vs ...float64) error {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return sculptFieldErr(field, "must be a finite number, got %v", v)
		}
	}
	return nil
}

var yamlLineRE = regexp.MustCompile(`^line (\d+): (.*)$`)

// ParseSculpt decodes a *.sculpt.yaml document strictly: an unknown or misspelt key, a value of the wrong type and a version other than SculptVersion are each an error diagnostic on its line.
func ParseSculpt(file string, data []byte) (*SculptDoc, []diag.Diagnostic) {
	var doc SculptDoc
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		var te *yaml.TypeError
		if !errors.As(err, &te) {
			return nil, []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Line: yamlErrLine(err.Error()), Message: err.Error()}}
		}
		var ds []diag.Diagnostic
		for _, msg := range te.Errors {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Message: msg,
				Fix: "use only the keys docs/authoring.md lists for sculpt files, with the types it gives"}
			if m := yamlLineRE.FindStringSubmatch(msg); m != nil {
				d.Line, _ = strconv.Atoi(m[1])
				d.Message = m[2]
			}
			ds = append(ds, d)
		}
		return nil, ds
	}
	if doc.Version != SculptVersion {
		line, col := loaderr.FindField(data, "version")
		return nil, []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Line: line, Column: col, Field: "version",
			Message: fmt.Sprintf("version is %d; kiln reads sculpt files of version %d", doc.Version, SculptVersion), Fix: fmt.Sprintf("set version: %d", SculptVersion)}}
	}
	return &doc, nil
}

// yamlErrLine returns the line number a yaml.v3 syntax error names ("yaml: line 3: ..."), or 0.
func yamlErrLine(msg string) int {
	if m := yamlLineRE.FindStringSubmatch(strings.TrimPrefix(msg, "yaml: ")); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// SculptDiagnostic turns a BuildSculptMesh error into an error diagnostic, placed on the line of the field a SculptFieldError names.
func SculptDiagnostic(file string, data []byte, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: file, Message: err.Error()}
	var fe *SculptFieldError
	if errors.As(err, &fe) && fe.Field != "" {
		d.Field = fe.Field
		d.Line, d.Column = loaderr.FindField(data, fe.Field)
	}
	return d
}

// BuildSculptMesh evaluates doc's smooth-blended signed distance field on a padded voxel grid and extracts a watertight, outward-wound, analytical-normal triangle mesh via Surface Nets. A value problem is a *SculptFieldError naming its field, and a surface that does not come out closed is an error rather than a mesh with holes.
func BuildSculptMesh(doc *SculptDoc, resOverride int) (render3d.Mesh, math3d.AABB, error) {
	if doc == nil || len(doc.Primitives) == 0 {
		return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr("primitives", "the sculpt has no primitives")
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
		return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr("mirror", "must be x, y or z, got %q", doc.Mirror)
	}
	if err := checkFinite("smoothness", doc.Smoothness); err != nil {
		return render3d.Mesh{}, math3d.AABB{}, err
	}
	if doc.Roughness != nil {
		if err := checkFinite("roughness", *doc.Roughness); err != nil {
			return render3d.Mesh{}, math3d.AABB{}, err
		}
	}
	if doc.Metallic != nil {
		if err := checkFinite("metallic", *doc.Metallic); err != nil {
			return render3d.Mesh{}, math3d.AABB{}, err
		}
	}
	defaultK := doc.Smoothness
	if defaultK < 0 {
		return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr("smoothness", "must be non-negative, got %v", defaultK)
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
		field := func(key string) string { return loaderr.Path("primitives", i, key) }
		for _, fv := range []struct {
			key string
			vs  []float64
		}{
			{"pos", p.Pos[:]}, {"radius", []float64{p.Radius}}, {"radiusB", []float64{p.RadiusB}}, {"tubeRadius", []float64{p.TubeRadius}},
			{"radii", p.Radii[:]}, {"size", p.Size[:]}, {"round", []float64{p.Round}}, {"a", p.A[:]}, {"b", p.B[:]},
		} {
			if err := checkFinite(field(fv.key), fv.vs...); err != nil {
				return render3d.Mesh{}, math3d.AABB{}, err
			}
		}
		sh := strings.ToLower(strings.TrimSpace(p.Shape))
		op := strings.ToLower(strings.TrimSpace(p.Op))
		if op == "" {
			op = "union"
		}
		if op != "union" && op != "subtract" && op != "intersect" {
			return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("op"), "unknown op %q (want union, subtract or intersect)", p.Op)
		}
		if i == 0 && op != "union" {
			// The first primitive starts the solid, so a subtract or intersect there has nothing to act on.
			return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("op"), "the first primitive must be a union (it starts the solid), got %q", op)
		}
		kVal := defaultK
		if p.K != nil {
			if err := checkFinite(field("k"), *p.K); err != nil {
				return render3d.Mesh{}, math3d.AABB{}, err
			}
			if *p.K < 0 {
				return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("k"), "must be non-negative, got %v", *p.K)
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
				return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("radius"), "sphere radius must be positive")
			}
			cp.r1 = p.Radius
			for c := range 3 {
				lo[c], hi[c] = p.Pos[c]-p.Radius, p.Pos[c]+p.Radius
			}
		case "ellipsoid":
			if p.Radii[0] <= 0 || p.Radii[1] <= 0 || p.Radii[2] <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("radii"), "ellipsoid radii must be positive")
			}
			cp.radii = p.Radii
			for c := range 3 {
				lo[c], hi[c] = p.Pos[c]-p.Radii[c], p.Pos[c]+p.Radii[c]
			}
		case "capsule":
			if p.Radius <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("radius"), "capsule radius must be positive")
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
				return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("size"), "box size must be positive")
			}
			cp.halfSize = [3]float64{p.Size[0] * 0.5, p.Size[1] * 0.5, p.Size[2] * 0.5}
			cp.round = math.Max(0, p.Round)
			for c := range 3 {
				lo[c] = p.Pos[c] - cp.halfSize[c] - cp.round
				hi[c] = p.Pos[c] + cp.halfSize[c] + cp.round
			}
		case "torus":
			if p.Radius <= 0 || p.TubeRadius <= 0 {
				return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("radius"), "torus radius and tubeRadius must be positive")
			}
			cp.r1, cp.r2 = p.Radius, p.TubeRadius
			extXZ := p.Radius + p.TubeRadius
			lo = [3]float64{p.Pos[0] - extXZ, p.Pos[1] - p.TubeRadius, p.Pos[2] - extXZ}
			hi = [3]float64{p.Pos[0] + extXZ, p.Pos[1] + p.TubeRadius, p.Pos[2] + extXZ}
		default:
			return render3d.Mesh{}, math3d.AABB{}, sculptFieldErr(field("shape"), "unknown shape %q (want sphere, ellipsoid, capsule, box or torus)", p.Shape)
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

	// A mirrored sculpt is symmetric about its plane, so the grid must be too: extend the bounds to mirror each other on that axis.
	mirAx := -1
	if docMirror != "" {
		mirAx = axisIdx(docMirror)
		h := math.Max(math.Abs(minB[mirAx]), math.Abs(maxB[mirAx]))
		minB[mirAx], maxB[mirAx] = -h, h
	}

	// Pad the bounds by the most a chain of smooth unions can grow the surface (each polynomial smin adds at most k/4, and a chain of them stays below the largest k), plus 2.5 exterior voxels so the outer grid layer is always outside and the mesh is closed. The voxel size depends on the padded span, so solve pad >= inflation + 2.5 * (span + 2*pad) / res for pad.
	span := [3]float64{maxB[0] - minB[0], maxB[1] - minB[1], maxB[2] - minB[2]}
	maxSpan := math.Max(span[0], math.Max(span[1], span[2]))
	inflation := math.Max(maxK, maxSpan*0.08)
	pad := (inflation + 2.5*maxSpan/float64(res)) / (1 - 5/float64(res))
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
	// Put a grid node exactly on the mirror plane: an even voxel count centred on 0 along the mirror axis, so node i and node n-i mirror each other.
	half := 0
	if mirAx >= 0 {
		n := []*int{&nx, &ny, &nz}[mirAx]
		*n += *n % 2
		half = *n / 2
		minB[mirAx] = -float64(half) * voxel
		maxB[mirAx] = float64(half) * voxel
	}
	// gridCoord is the world coordinate of grid node i on axis c; on the mirror axis it is an exact integer multiple of the voxel, so mirrored nodes sample exactly mirrored points.
	gridCoord := func(c, i int) float64 {
		if c == mirAx {
			return float64(i-half) * voxel
		}
		return minB[c] + float64(i)*voxel
	}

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
				// Join a primitive and its reflection with a hard union: a smooth one would inflate every primitive near the plane by up to k/4 and bridge it to its own reflection. The primitive's op blends the pair into the rest of the field.
				dp = math.Min(dp, evalPrim(cp, mx, my, mz))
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
		wz := gridCoord(2, z)
		for y := range sy {
			wy := gridCoord(1, y)
			base := (z*sy + y) * sx
			for x := range sx {
				wx := gridCoord(0, x)
				field[base+x] = evalSDF(wx, wy, wz)
			}
		}
	}

	// Eliminate 2x2 checkerboard sign faces so every dual quad edge has manifold incidence == 2 (guaranteeing watertightness). A face is resolved by moving its inside corner closest to the surface just outside. The move only ever turns inside corners outside, never back, so the passes converge: each one that changes anything removes at least one inside corner.
	resolveCheckerboard := func(i0, i1, i2, i3 int) bool {
		s0, s1, s2, s3 := field[i0] < 0, field[i1] < 0, field[i2] < 0, field[i3] < 0
		if s0 != s3 || s1 != s2 || s0 == s1 {
			return false
		}
		best := -1
		for _, id := range [4]int{i0, i1, i2, i3} {
			if field[id] < 0 && (best < 0 || field[id] > field[best]) {
				best = id
			}
		}
		field[best] = 1e-6
		return true
	}
	for {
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
				loX, hiX := gridCoord(0, x)+inset, gridCoord(0, x+1)-inset
				loY, hiY := gridCoord(1, y)+inset, gridCoord(1, y+1)-inset
				loZ, hiZ := gridCoord(2, z)+inset, gridCoord(2, z+1)-inset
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
	if boundary, nonManifold := countOpenEdges(indices); boundary > 0 || nonManifold > 0 {
		return render3d.Mesh{}, math3d.AABB{}, fmt.Errorf("sculpt surface is not closed (%d boundary edges, %d non-manifold edges); raise resolution or simplify the primitives", boundary, nonManifold)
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

// countOpenEdges counts the undirected edges of the triangle list indices used by one triangle (boundary) and by more than two (non-manifold); a closed manifold surface has neither.
func countOpenEdges(indices []uint32) (boundary, nonManifold int) {
	uses := make(map[[2]uint32]int, len(indices))
	for t := 0; t+2 < len(indices); t += 3 {
		for k := range 3 {
			a, b := indices[t+k], indices[t+(k+1)%3]
			if a > b {
				a, b = b, a
			}
			uses[[2]uint32{a, b}]++
		}
	}
	for _, n := range uses {
		switch {
		case n == 1:
			boundary++
		case n > 2:
			nonManifold++
		}
	}
	return boundary, nonManifold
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
