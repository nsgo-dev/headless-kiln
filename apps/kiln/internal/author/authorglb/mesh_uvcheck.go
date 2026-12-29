package authorglb

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	muvcDefaultTextureSize = 1024
	muvcMinTextureSize     = 16
	muvcUnitBoxEps         = 1e-5
	muvcDegenerateEps      = 1e-10
	muvcWorldAreaEps       = 1e-12
	muvcOverlapMaxTol      = 1e-7
	muvcOverlapMinTol      = 1e-12
	muvcAABBRejectEps      = 1e-9
	muvcMinGridRes         = 4
	muvcMaxGridRes         = 128
)

// MeshUVCheckOptions configures CheckMeshUVBuilt and CheckMeshUVGLB.
type MeshUVCheckOptions struct {
	// UVChannel selects the UV set to inspect: 0 (TEXCOORD_0) or 1 (TEXCOORD_1, lightmap UV).
	UVChannel int
	// TextureSize is the reference square texture resolution in pixels (>= 16, default 1024)
	// used to compute texel density in px/meter.
	TextureSize int
	// CheckOverlaps detects strictly interior-overlapping UV triangle pairs using a deterministic
	// uniform 2D spatial grid and exact 2D triangle-triangle SAT test (default true).
	CheckOverlaps bool
	// RequireUnitBox fails the check when UVs are missing or any UV falls outside [0,1]x[0,1] (within 1e-5).
	RequireUnitBox bool
	// NoOverlaps fails the check when OverlappingPairs > 0.
	NoOverlaps bool
	// NoFlipped fails the check when FlippedTriangles, the triangles whose UVs are mirrored on the surface so that text reads backwards, is > 0.
	NoFlipped bool
	// NoDegenerate fails the check when DegenerateUVTris > 0.
	NoDegenerate bool
	// MinCoverage fails the check when > 0 and Coverage < MinCoverage (must be in [0, 1]).
	MinCoverage float64
	// LightmapRes, when > 0, measures each mesh's UVChannel as a lightmap of that many texels per side (8 to MaxLightmapCheckResolution): gutters, overlaps, small charts, charts outside [0,1] and the smallest resolution that keeps MinGutterPx, failing the check on any finding.
	LightmapRes int
	// MinGutterPx is the fewest texels no chart samples that must separate two charts in lightmap mode.
	MinGutterPx int
	// MinChartPx is the smallest chart side, in texels, lightmap mode accepts.
	MinChartPx int
	// RequireTexelSnap fails lightmap mode when a chart's bounds are off Unreal Engine's lightmap texel grid.
	RequireTexelSnap bool
}

// DefaultMeshUVCheckOptions returns the default UV quality validation options.
func DefaultMeshUVCheckOptions() MeshUVCheckOptions {
	return MeshUVCheckOptions{
		UVChannel:     0,
		TextureSize:   muvcDefaultTextureSize,
		CheckOverlaps: true,
		MinGutterPx:   authorcore.DefaultLightmapMinGutterPx,
		MinChartPx:    authorcore.DefaultLightmapMinChartPx,
	}
}

// MeshUVCheckReport summarizes UV layout quality, lightmap readiness, and texel density metrics.
type MeshUVCheckReport struct {
	Input             string     `json:"input,omitempty"`
	UVChannel         int        `json:"uvChannel"`
	TextureSize       int        `json:"textureSize"`
	HasUVs            bool       `json:"hasUVs"`
	Vertices          int        `json:"vertices"`
	Triangles         int        `json:"triangles"`
	UVMin             [2]float64 `json:"uvMin"`
	UVMax             [2]float64 `json:"uvMax"`
	OutOfUnitBoxVerts int        `json:"outOfUnitBoxVerts"`
	FlippedTriangles  int        `json:"flippedTriangles"`
	DegenerateUVTris  int        `json:"degenerateUVTris"`
	OverlappingPairs  int        `json:"overlappingPairs"`
	TotalUVArea       float64    `json:"totalUVArea"`
	Coverage          float64    `json:"coverage"`
	TexelDensityMin   float64    `json:"texelDensityMin"`
	TexelDensityMax   float64    `json:"texelDensityMax"`
	TexelDensityAvg   float64    `json:"texelDensityAvg"`
	TexelDensityRatio float64    `json:"texelDensityRatio"`
	// LightmapRes, MinGutterPx and Lightmap are set in lightmap mode: one report per mesh.
	LightmapRes int                    `json:"lightmapRes,omitempty"`
	MinGutterPx int                    `json:"minGutterPx,omitempty"`
	Lightmap    []MeshLightmapUVReport `json:"lightmap,omitempty"`
	Violations  []string               `json:"violations,omitempty"`
	Pass        bool                   `json:"pass"`
}

// muvcRoundingArea returns how far the area of the triangle abc can be off through the rounding of its corners to float32.
func muvcRoundingArea(a, b, c [2]float64) float64 {
	var size, edge float64
	for i, p := range [3][2]float64{a, b, c} {
		q := [3][2]float64{b, c, a}[i]
		size = max(size, math.Abs(p[0]), math.Abs(p[1]))
		edge = max(edge, math.Hypot(q[0]-p[0], q[1]-p[1]))
	}
	return size * edge * 0x1p-22
}

type muvcTri2D struct {
	p    [3][2]float64
	minU float64
	maxU float64
	minV float64
	maxV float64
	cx0  int
	cx1  int
	cy0  int
	cy1  int
}

func muvcNormalizeOptions(o *MeshUVCheckOptions) error {
	if o.UVChannel != 0 && o.UVChannel != 1 {
		return fmt.Errorf("meshuvcheck: uv-channel must be 0 or 1, got %d", o.UVChannel)
	}
	if o.TextureSize < muvcMinTextureSize {
		return fmt.Errorf("meshuvcheck: tex-size must be >= %d, got %d", muvcMinTextureSize, o.TextureSize)
	}
	if !muvcIsFinite(o.MinCoverage) || o.MinCoverage < 0 || o.MinCoverage > 1 {
		return fmt.Errorf("meshuvcheck: min-coverage must be finite and in [0, 1], got %v", o.MinCoverage)
	}
	if o.LightmapRes != 0 {
		if o.LightmapRes < authormeshbook.LmuvMinResolution || o.LightmapRes > authorcore.MaxLightmapCheckResolution {
			return fmt.Errorf("meshuvcheck: lightmap-res must be between %d and %d, got %d", authormeshbook.LmuvMinResolution, authorcore.MaxLightmapCheckResolution, o.LightmapRes)
		}
		if o.MinGutterPx < 0 || o.MinChartPx < 0 {
			return fmt.Errorf("meshuvcheck: min-gutter-px and min-chart-px must be >= 0, got %d and %d", o.MinGutterPx, o.MinChartPx)
		}
	}
	return nil
}

// CheckMeshUVBuilt validates UV layout quality, winding, degeneracy, overlaps, coverage,
// and texel density across all drawables in b without mutating b.
func CheckMeshUVBuilt(b *scenemodel.Built, opts MeshUVCheckOptions) (MeshUVCheckReport, error) {
	if b == nil {
		return MeshUVCheckReport{}, errors.New("meshuvcheck: nil built scene")
	}
	if err := muvcNormalizeOptions(&opts); err != nil {
		return MeshUVCheckReport{}, err
	}

	rep := MeshUVCheckReport{
		UVChannel:   opts.UVChannel,
		TextureSize: opts.TextureSize,
		Pass:        true,
	}

	ident := math3d.Mat4Identity()
	texSizeSq := float64(opts.TextureSize) * float64(opts.TextureSize)
	runOverlaps := opts.CheckOverlaps || opts.NoOverlaps

	var uvMin, uvMax [2]float64
	hasUVBounds := false

	var tdMin, tdMax float64
	var tdWeightedSum, tdWeightTotal float64
	hasTD := false

	var uvTris []muvcTri2D

	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 {
			continue
		}
		var wm math3d.Mat4
		hasWM, mirrored := false, false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
				mirrored = m.Det() < 0 && d.Skin == nil // a skinned mesh follows its joints and not its node
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			rep.Vertices += n

			var uvs []math3d.Vec2
			if opts.UVChannel == 1 {
				uvs = p.Mesh.UV2s
			} else {
				uvs = p.Mesh.UVs
			}
			partHasUVs := len(uvs) == n
			if partHasUVs {
				rep.HasUVs = true
				for i := 0; i < n; i++ {
					u := float64(uvs[i].X)
					v := float64(uvs[i].Y)
					if !muvcIsFinite(u) || !muvcIsFinite(v) {
						rep.OutOfUnitBoxVerts++
						continue
					}
					if !hasUVBounds {
						uvMin = [2]float64{u, v}
						uvMax = [2]float64{u, v}
						hasUVBounds = true
					} else {
						if u < uvMin[0] {
							uvMin[0] = u
						}
						if u > uvMax[0] {
							uvMax[0] = u
						}
						if v < uvMin[1] {
							uvMin[1] = v
						}
						if v > uvMax[1] {
							uvMax[1] = v
						}
					}
					if u < -muvcUnitBoxEps || u > 1.0+muvcUnitBoxEps || v < -muvcUnitBoxEps || v > 1.0+muvcUnitBoxEps {
						rep.OutOfUnitBoxVerts++
					}
				}
			}

			worldPos := make([][3]float64, n)
			validPos := make([]bool, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if muvcIsFiniteVec3(wp) {
					worldPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
					validPos[i] = true
				}
			}

			indices := p.Mesh.Indices
			triCount := 0
			indexed := len(indices) >= 3
			if indexed {
				triCount = len(indices) / 3
			} else if len(indices) == 0 && n >= 3 {
				triCount = n / 3
			}

			for t := 0; t < triCount; t++ {
				var i0, i1, i2 int
				if indexed {
					i0 = int(indices[t*3])
					i1 = int(indices[t*3+1])
					i2 = int(indices[t*3+2])
				} else {
					i0 = t * 3
					i1 = t*3 + 1
					i2 = t*3 + 2
				}
				if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
					continue
				}
				rep.Triangles++

				if !partHasUVs {
					continue
				}

				a := [2]float64{float64(uvs[i0].X), float64(uvs[i0].Y)}
				b2 := [2]float64{float64(uvs[i1].X), float64(uvs[i1].Y)}
				c := [2]float64{float64(uvs[i2].X), float64(uvs[i2].Y)}
				if !muvcIsFinite(a[0]) || !muvcIsFinite(a[1]) ||
					!muvcIsFinite(b2[0]) || !muvcIsFinite(b2[1]) ||
					!muvcIsFinite(c[0]) || !muvcIsFinite(c[1]) {
					rep.DegenerateUVTris++
					continue
				}

				signedArea := 0.5 * ((b2[0]-a[0])*(c[1]-a[1]) - (b2[1]-a[1])*(c[0]-a[0]))
				absArea := math.Abs(signedArea)
				if !muvcIsFinite(signedArea) || absArea < muvcDegenerateEps {
					rep.DegenerateUVTris++
					continue
				}

				// glTF's V points down the image, so a face whose texture reads as it should has a negative area here and a mirrored one a positive area; a node that mirrors its mesh turns that round.
				if (signedArea > 0) != mirrored {
					// The corners of a sliver thinner than a step of float32, as booleans leave along a cut, may have been rounded past one another.
					if absArea <= muvcRoundingArea(a, b2, c) {
						rep.DegenerateUVTris++
						continue
					}
					rep.FlippedTriangles++
				}
				rep.TotalUVArea += absArea

				if runOverlaps {
					uvTris = append(uvTris, muvcMakeTri2D(a, b2, c))
				}

				if validPos[i0] && validPos[i1] && validPos[i2] {
					wArea := muvcTriArea3D(worldPos[i0], worldPos[i1], worldPos[i2])
					if muvcIsFinite(wArea) && wArea > muvcWorldAreaEps {
						td := math.Sqrt(absArea * texSizeSq / wArea)
						if muvcIsFinite(td) {
							if !hasTD {
								tdMin = td
								tdMax = td
								hasTD = true
							} else {
								if td < tdMin {
									tdMin = td
								}
								if td > tdMax {
									tdMax = td
								}
							}
							tdWeightedSum += td * wArea
							tdWeightTotal += wArea
						}
					}
				}
			}
		}
	}

	if hasUVBounds {
		rep.UVMin = [2]float64{muvcCleanZero(uvMin[0]), muvcCleanZero(uvMin[1])}
		rep.UVMax = [2]float64{muvcCleanZero(uvMax[0]), muvcCleanZero(uvMax[1])}
	}

	rep.TotalUVArea = muvcCleanZero(rep.TotalUVArea)
	coverage := rep.TotalUVArea
	if coverage < 0 {
		coverage = 0
	}
	if coverage > 1 {
		coverage = 1
	}
	rep.Coverage = muvcCleanZero(coverage)

	if hasTD {
		rep.TexelDensityMin = muvcCleanZero(tdMin)
		rep.TexelDensityMax = muvcCleanZero(tdMax)
		if tdWeightTotal > 0 {
			rep.TexelDensityAvg = muvcCleanZero(tdWeightedSum / tdWeightTotal)
		}
		if tdMin > 0 {
			rep.TexelDensityRatio = muvcCleanZero(tdMax / tdMin)
		}
	}

	if runOverlaps && len(uvTris) >= 2 {
		rep.OverlappingPairs = muvcCountOverlappingPairs(uvTris)
	}

	muvcEvaluateGates(&rep, opts)
	if opts.LightmapRes > 0 {
		var lv []string
		rep.LightmapRes, rep.MinGutterPx = opts.LightmapRes, opts.MinGutterPx
		rep.Lightmap, lv = checkLightmapUV(b, opts.UVChannel, opts, nil)
		rep.Violations = append(rep.Violations, lv...)
		rep.Pass = len(rep.Violations) == 0
	}
	return rep, nil
}

// CheckMeshUVGLB loads inPath read-only and returns its MeshUVCheckReport.
// Even when report.Pass is false due to enabled lint gates, CheckMeshUVGLB returns (report, nil)
// so callers can render the report before exiting non-zero.
func CheckMeshUVGLB(inPath string, opts MeshUVCheckOptions) (MeshUVCheckReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshUVCheckReport{}, errors.New("meshuvcheck: input path is required")
	}
	if err := muvcNormalizeOptions(&opts); err != nil {
		return MeshUVCheckReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshUVCheckReport{}, fmt.Errorf("meshuvcheck: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshUVCheckReport{}, fmt.Errorf("meshuvcheck: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshUVCheckReport{}, fmt.Errorf("meshuvcheck: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshUVCheckReport{}, fmt.Errorf("meshuvcheck: load %s: %s", inPath, d.Message)
			}
		}
		return MeshUVCheckReport{}, fmt.Errorf("meshuvcheck: load %s: empty scene", inPath)
	}

	rep, err := CheckMeshUVBuilt(sc.Built, opts)
	if err != nil {
		return MeshUVCheckReport{}, err
	}
	rep.Input = inPath
	return rep, nil
}

func muvcEvaluateGates(rep *MeshUVCheckReport, opts MeshUVCheckOptions) {
	var violations []string
	if opts.RequireUnitBox {
		if !rep.HasUVs {
			violations = append(violations, fmt.Sprintf("UV channel %d is missing", opts.UVChannel))
		} else if rep.OutOfUnitBoxVerts > 0 {
			violations = append(violations, fmt.Sprintf("%d UV vertices outside [0,1] unit box", rep.OutOfUnitBoxVerts))
		}
	}
	if opts.NoOverlaps && rep.OverlappingPairs > 0 {
		violations = append(violations, fmt.Sprintf("%d overlapping UV triangle pairs", rep.OverlappingPairs))
	}
	if opts.NoFlipped && rep.FlippedTriangles > 0 {
		violations = append(violations, fmt.Sprintf("%d flipped UV triangles, mirrored on the surface", rep.FlippedTriangles))
	}
	if opts.NoDegenerate && rep.DegenerateUVTris > 0 {
		violations = append(violations, fmt.Sprintf("%d degenerate UV triangles", rep.DegenerateUVTris))
	}
	if opts.MinCoverage > 0 && rep.Coverage < opts.MinCoverage {
		violations = append(violations, fmt.Sprintf("UV coverage %.4f < min-coverage %.4f", rep.Coverage, opts.MinCoverage))
	}
	rep.Violations = violations
	rep.Pass = len(violations) == 0
}

func muvcMakeTri2D(a, b, c [2]float64) muvcTri2D {
	minU := math.Min(a[0], math.Min(b[0], c[0]))
	maxU := math.Max(a[0], math.Max(b[0], c[0]))
	minV := math.Min(a[1], math.Min(b[1], c[1]))
	maxV := math.Max(a[1], math.Max(b[1], c[1]))
	return muvcTri2D{
		p:    [3][2]float64{a, b, c},
		minU: minU,
		maxU: maxU,
		minV: minV,
		maxV: maxV,
	}
}

func muvcCountOverlappingPairs(tris []muvcTri2D) int {
	n := len(tris)
	if n < 2 {
		return 0
	}

	gMinU, gMaxU := tris[0].minU, tris[0].maxU
	gMinV, gMaxV := tris[0].minV, tris[0].maxV
	for i := 1; i < n; i++ {
		if tris[i].minU < gMinU {
			gMinU = tris[i].minU
		}
		if tris[i].maxU > gMaxU {
			gMaxU = tris[i].maxU
		}
		if tris[i].minV < gMinV {
			gMinV = tris[i].minV
		}
		if tris[i].maxV > gMaxV {
			gMaxV = tris[i].maxV
		}
	}

	res := int(math.Ceil(math.Sqrt(float64(n))))
	if res < muvcMinGridRes {
		res = muvcMinGridRes
	}
	if res > muvcMaxGridRes {
		res = muvcMaxGridRes
	}

	spanU := gMaxU - gMinU
	spanV := gMaxV - gMinV
	nx := res
	ny := res
	if spanU <= 1e-12 {
		nx = 1
		spanU = 1.0
	}
	if spanV <= 1e-12 {
		ny = 1
		spanV = 1.0
	}
	invCellW := float64(nx) / spanU
	invCellH := float64(ny) / spanV

	cells := make([][]int, nx*ny)
	for i := range tris {
		t := &tris[i]
		cx0 := muvcClampInt(int(math.Floor((t.minU-gMinU)*invCellW)), 0, nx-1)
		cx1 := muvcClampInt(int(math.Floor((t.maxU-gMinU)*invCellW)), 0, nx-1)
		cy0 := muvcClampInt(int(math.Floor((t.minV-gMinV)*invCellH)), 0, ny-1)
		cy1 := muvcClampInt(int(math.Floor((t.maxV-gMinV)*invCellH)), 0, ny-1)
		t.cx0, t.cx1, t.cy0, t.cy1 = cx0, cx1, cy0, cy1
		for cy := cy0; cy <= cy1; cy++ {
			row := cy * nx
			for cx := cx0; cx <= cx1; cx++ {
				cells[row+cx] = append(cells[row+cx], i)
			}
		}
	}

	overlaps := 0
	for cy := 0; cy < ny; cy++ {
		row := cy * nx
		for cx := 0; cx < nx; cx++ {
			bucket := cells[row+cx]
			bn := len(bucket)
			if bn < 2 {
				continue
			}
			for ia := 0; ia < bn; ia++ {
				aIdx := bucket[ia]
				ta := &tris[aIdx]
				for ib := ia + 1; ib < bn; ib++ {
					bIdx := bucket[ib]
					tb := &tris[bIdx]
					// Test each candidate pair once, at their lexicographically first shared cell.
					firstX := ta.cx0
					if tb.cx0 > firstX {
						firstX = tb.cx0
					}
					if cx != firstX {
						continue
					}
					firstY := ta.cy0
					if tb.cy0 > firstY {
						firstY = tb.cy0
					}
					if cy != firstY {
						continue
					}
					// Fast 2D AABB rejection (strictly interior overlap required).
					if ta.maxU <= tb.minU+muvcAABBRejectEps || tb.maxU <= ta.minU+muvcAABBRejectEps ||
						ta.maxV <= tb.minV+muvcAABBRejectEps || tb.maxV <= ta.minV+muvcAABBRejectEps {
						continue
					}
					if muvcTrisOverlap2D(ta, tb) {
						overlaps++
					}
				}
			}
		}
	}
	return overlaps
}

// muvcTrisOverlap2D reports whether the open interiors of 2D triangles a and b intersect,
// using the 2D Separating Axis Theorem over all 6 edge normals. Shared vertices and
// shared edges do not count as overlaps.
func muvcTrisOverlap2D(a, b *muvcTri2D) bool {
	if muvcHasSeparatingEdge(a, b) {
		return false
	}
	if muvcHasSeparatingEdge(b, a) {
		return false
	}
	return true
}

func muvcHasSeparatingEdge(src, other *muvcTri2D) bool {
	for i := 0; i < 3; i++ {
		p0 := src.p[i]
		p1 := src.p[(i+1)%3]
		dx := p1[0] - p0[0]
		dy := p1[1] - p0[1]
		edgeLen := math.Hypot(dx, dy)
		if edgeLen <= 1e-15 {
			continue
		}
		// Unit normal perpendicular to edge.
		nx := -dy / edgeLen
		ny := dx / edgeLen

		minA, maxA := muvcProjectTri(src, nx, ny)
		minB, maxB := muvcProjectTri(other, nx, ny)

		span := math.Min(maxA-minA, maxB-minB)
		tol := math.Min(muvcOverlapMaxTol, 0.25*span)
		if tol < muvcOverlapMinTol {
			tol = muvcOverlapMinTol
		}
		if maxA <= minB+tol || maxB <= minA+tol {
			return true
		}
	}
	return false
}

func muvcProjectTri(t *muvcTri2D, nx, ny float64) (float64, float64) {
	d0 := t.p[0][0]*nx + t.p[0][1]*ny
	d1 := t.p[1][0]*nx + t.p[1][1]*ny
	d2 := t.p[2][0]*nx + t.p[2][1]*ny
	lo := d0
	hi := d0
	if d1 < lo {
		lo = d1
	}
	if d1 > hi {
		hi = d1
	}
	if d2 < lo {
		lo = d2
	}
	if d2 > hi {
		hi = d2
	}
	return lo, hi
}

func muvcTriArea3D(a, b, c [3]float64) float64 {
	e1x := b[0] - a[0]
	e1y := b[1] - a[1]
	e1z := b[2] - a[2]
	e2x := c[0] - a[0]
	e2y := c[1] - a[1]
	e2z := c[2] - a[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	return 0.5 * math.Sqrt(cx*cx+cy*cy+cz*cz)
}

func muvcClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func muvcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func muvcIsFiniteVec3(v math3d.Vec3) bool {
	return muvcIsFinite(float64(v.X)) && muvcIsFinite(float64(v.Y)) && muvcIsFinite(float64(v.Z))
}

func muvcCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}
