package authormeshcolorbake

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// GridFillOptions configures GridFillBuilt and GridFillGLB (Blender Face -> Grid Fill).
type GridFillOptions struct {
	// Span is the number of grid columns; the rows follow from the loop size as n/2 - Span. Zero picks the span whose four corners turn the sharpest, preferring the squarest grid on ties.
	Span int
	// Offset rotates the loop vertex that becomes the first grid corner. With Span zero, the count starts from the sharpest corner.
	Offset int
	// Loop fills only the loop with this index in detection order; -1 fills every open boundary loop.
	Loop int
}

// DefaultGridFillOptions returns the default Grid Fill options.
func DefaultGridFillOptions() GridFillOptions {
	return GridFillOptions{Loop: -1}
}

// GridFillLoop describes one filled loop.
type GridFillLoop struct {
	Index     int `json:"index"`
	Vertices  int `json:"vertices"`
	Span      int `json:"span"`
	Rows      int `json:"rows"`
	Offset    int `json:"offset"`
	Quads     int `json:"quads"`
	Triangles int `json:"triangles"`
}

// GridFillReport summarizes a GridFillBuilt or GridFillGLB run.
type GridFillReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings        []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input           string            `json:"input,omitempty"`
	Output          string            `json:"output,omitempty"`
	InputTriangles  int               `json:"inputTriangles"`
	OutputTriangles int               `json:"outputTriangles"`
	DetectedLoops   int               `json:"detectedLoops"`
	FilledLoops     int               `json:"filledLoops"`
	AddedQuads      int               `json:"addedQuads"`
	AddedTriangles  int               `json:"addedTriangles"`
	Loops           []GridFillLoop    `json:"loops"`
}

// GridFillBuilt fills closed open boundary loops on the visible drawable parts of b with quad grids (two triangles per quad) in place. The border between two parts is no such loop, and a hole that runs along several parts is left alone. The grid is a Coons patch over the loop split into four sides of Span, rows, Span and rows edges; it gets its own vertices with grid UVs and smooth normals, wound to match the surrounding faces.
func GridFillBuilt(b *scenemodel.Built, opts GridFillOptions) (GridFillReport, error) {
	if b == nil {
		return GridFillReport{}, errors.New("gridfill: nil built scene")
	}
	if opts.Span < 0 {
		return GridFillReport{}, fmt.Errorf("gridfill: span must be >= 0, got %d", opts.Span)
	}
	if opts.Loop < -1 {
		return GridFillReport{}, fmt.Errorf("gridfill: loop must be -1 (all) or a loop index, got %d", opts.Loop)
	}

	ident := math3d.Mat4Identity()
	var parts []mbrgPartRef
	inputTris := 0
	for di, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mbrgNodeVisible(d.Node)) {
			continue
		}
		wm, invWM, isIdent := ident, ident, true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				if inv, ok := wm.Inverse(); ok {
					invWM = inv
				}
			}
		}
		m3 := wm.Mat3()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tris := mbrgExtractTriangles(&p.Mesh)
			inputTris += len(tris)
			if len(p.Mesh.Positions) == 0 || len(tris) == 0 {
				continue
			}
			parts = append(parts, mbrgPartRef{drawableIdx: di, partIdx: pi, part: p, wm: wm, invWM: invWM, m3: m3, isIdent: isIdent})
		}
	}
	loops := mbrgPartsLoops(b, parts)
	if len(loops) == 0 {
		return GridFillReport{}, errors.New("gridfill: no open boundary loops found; the border between two materials is none, and kiln cap closes a hole that runs along several")
	}
	sort.SliceStable(loops, func(i, j int) bool {
		if loops[i].partRefIdx != loops[j].partRefIdx {
			return loops[i].partRefIdx < loops[j].partRefIdx
		}
		return loops[i].minSpatial < loops[j].minSpatial
	})

	selected := make([]int, 0, len(loops))
	if opts.Loop >= 0 {
		if opts.Loop >= len(loops) {
			return GridFillReport{}, fmt.Errorf("gridfill: loop %d out of range, found %d open boundary loops", opts.Loop, len(loops))
		}
		selected = append(selected, opts.Loop)
	} else {
		for i := range loops {
			selected = append(selected, i)
		}
	}

	// Plan every loop before touching any mesh so a bad loop leaves the scene unchanged.
	type plan struct {
		idx                 int
		verts               []mbrgLoopVertex
		span, rows, rotated int
	}
	plans := make([]plan, 0, len(selected))
	for _, li := range selected {
		verts := loops[li].verts
		span, start, err := gfillPlanLoop(verts, opts.Span, opts.Offset)
		if err != nil {
			return GridFillReport{}, fmt.Errorf("gridfill: loop %d: %w", li, err)
		}
		plans = append(plans, plan{idx: li, verts: mbrgRotateVerts(verts, start), span: span, rows: len(verts)/2 - span, rotated: start})
	}

	rep := GridFillReport{InputTriangles: inputTris, DetectedLoops: len(loops), Loops: []GridFillLoop{}}
	for _, pl := range plans {
		ref := parts[loops[pl.idx].partRefIdx]
		quads := gfillFillLoop(ref, pl.verts, pl.span, pl.rows)
		rep.Loops = append(rep.Loops, GridFillLoop{
			Index: pl.idx, Vertices: len(pl.verts), Span: pl.span, Rows: pl.rows,
			Offset: pl.rotated, Quads: quads, Triangles: 2 * quads,
		})
		rep.FilledLoops++
		rep.AddedQuads += quads
		rep.AddedTriangles += 2 * quads
	}
	rep.OutputTriangles = inputTris + rep.AddedTriangles
	return rep, nil
}

// gfillPlanLoop validates a loop and returns its span and the index of the vertex that becomes grid corner (0,0).
func gfillPlanLoop(verts []mbrgLoopVertex, span, offset int) (int, int, error) {
	n := len(verts)
	if n < 4 || n%2 != 0 {
		return 0, 0, fmt.Errorf("grid fill needs an even number of loop vertices (at least 4), got %d", n)
	}
	half := n / 2
	if span > half-1 {
		return 0, 0, fmt.Errorf("span %d leaves no rows for a %d-vertex loop (max span %d)", span, n, half-1)
	}

	// Reject loops that enclose no area (collinear or folded flat onto themselves).
	var newell [3]float64
	perim := 0.0
	for i := 0; i < n; i++ {
		a, b := verts[i].pos, verts[(i+1)%n].pos
		newell = mbrgAdd3(newell, mbrgCross3(a, b))
		perim += mbrgLen3(mbrgSub3(b, a))
	}
	if perim <= mbrgEps || 0.5*mbrgLen3(newell) <= 1e-9*perim*perim {
		return 0, 0, errors.New("loop is degenerate: it encloses no area")
	}

	turn := make([]float64, n)
	for i := 0; i < n; i++ {
		in := mbrgNormalize3(mbrgSub3(verts[i].pos, verts[(i+n-1)%n].pos))
		out := mbrgNormalize3(mbrgSub3(verts[(i+1)%n].pos, verts[i].pos))
		turn[i] = math.Acos(math.Max(-1, math.Min(1, mbrgDot3(in, out))))
	}

	start := 0
	if span == 0 {
		// Anchor at the sharpest corner, then choose the span that lands the other three corners on the sharpest turns.
		for i := 1; i < n; i++ {
			if turn[i] > turn[start]+1e-6 {
				start = i
			}
		}
		best := math.Inf(-1)
		for s := 1; s <= half-1; s++ {
			r := half - s
			score := turn[start] + turn[(start+s)%n] + turn[(start+s+r)%n] + turn[(start+2*s+r)%n]
			if span == 0 || score > best+1e-6 || (math.Abs(score-best) <= 1e-6 && gfillAbsInt(s-r) < gfillAbsInt(2*span-half)) {
				best, span = score, s
			}
		}
	}
	start = ((start+offset)%n + n) % n
	return span, start, nil
}

func gfillAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// gfillFillLoop appends a span x rows quad grid bounded by verts (already rotated so verts[0] is corner (0,0)) to the part and returns the quad count.
func gfillFillLoop(ref mbrgPartRef, verts []mbrgLoopVertex, span, rows int) int {
	n := len(verts)
	at := func(k int) [3]float64 { return verts[((k%n)+n)%n].pos }
	src := func(k int) int { return verts[((k%n)+n)%n].origIdx }
	bottom := func(i int) int { return i }
	right := func(j int) int { return span + j }
	top := func(i int) int { return span + rows + (span - i) }
	left := func(j int) int { return 2*span + rows + (rows - j) }

	c00, c10, c11, c01 := at(0), at(span), at(span+rows), at(2*span+rows)
	w := span + 1
	grid := make([][3]float64, w*(rows+1))
	srcIdx := make([]int, len(grid))
	for j := 0; j <= rows; j++ {
		t := float64(j) / float64(rows)
		for i := 0; i <= span; i++ {
			s := float64(i) / float64(span)
			g := j*w + i
			switch {
			case j == 0:
				grid[g], srcIdx[g] = at(bottom(i)), src(bottom(i))
				continue
			case j == rows:
				grid[g], srcIdx[g] = at(top(i)), src(top(i))
				continue
			case i == 0:
				grid[g], srcIdx[g] = at(left(j)), src(left(j))
				continue
			case i == span:
				grid[g], srcIdx[g] = at(right(j)), src(right(j))
				continue
			}
			// Bilinearly blended Coons patch.
			var p [3]float64
			for c := 0; c < 3; c++ {
				p[c] = (1-t)*at(bottom(i))[c] + t*at(top(i))[c] +
					(1-s)*at(left(j))[c] + s*at(right(j))[c] -
					((1-s)*(1-t)*c00[c] + s*(1-t)*c10[c] + (1-s)*t*c01[c] + s*t*c11[c])
			}
			grid[g], srcIdx[g] = p, src(bottom(i))
		}
	}

	// The loop runs along the surrounding faces' edges, so the fill winds the other way.
	var tris [][3]int
	for j := 0; j < rows; j++ {
		for i := 0; i < span; i++ {
			p00, p10 := j*w+i, j*w+i+1
			p01, p11 := (j+1)*w+i, (j+1)*w+i+1
			tris = append(tris, [3]int{p00, p01, p11}, [3]int{p00, p11, p10})
		}
	}
	normals := make([][3]float64, len(grid))
	for _, tr := range tris {
		fn := mbrgCross3(mbrgSub3(grid[tr[1]], grid[tr[0]]), mbrgSub3(grid[tr[2]], grid[tr[0]]))
		for _, v := range tr {
			normals[v] = mbrgAdd3(normals[v], fn)
		}
	}

	m := &ref.part.Mesh
	origN := len(m.Positions)
	origTris := mbrgExtractTriangles(m)
	hasUV2s := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinearColors := len(m.LinearColors) == origN
	hasTangents := len(m.Tangents) == origN
	hasPartVColors := len(ref.part.VertexColors) == origN
	hasSkin := ref.part.Skin != nil && len(ref.part.Skin.Joints) == origN && len(ref.part.Skin.Weights) == origN
	if len(m.Normals) != origN {
		m.Normals = mbrgComputeFallbackNormals(m.Positions, origTris)
	}
	if len(m.UVs) != origN {
		uvs := make([]math3d.Vec2, origN)
		copy(uvs, m.UVs)
		m.UVs = uvs
	}

	base := uint32(origN)
	for g, wp := range grid {
		i, j := g%w, g/w
		uv := math3d.Vec2{X: mbrgCleanZero32(float32(float64(i) / float64(span))), Y: mbrgCleanZero32(float32(float64(j) / float64(rows)))}
		m.Positions = append(m.Positions, mbrgWorldPointToLocal(wp, ref.invWM, ref.isIdent))
		m.Normals = append(m.Normals, mbrgWorldNormalToLocal(mbrgNormalize3(normals[g]), ref.m3, ref.isIdent))
		m.UVs = append(m.UVs, uv)
		s := srcIdx[g]
		if hasUV2s {
			m.UV2s = append(m.UV2s, uv)
		}
		if hasColors {
			m.Colors = append(m.Colors, m.Colors[s])
		}
		if hasLinearColors {
			m.LinearColors = append(m.LinearColors, m.LinearColors[s])
		}
		if hasTangents {
			m.Tangents = append(m.Tangents, m.Tangents[s])
		}
		if hasPartVColors {
			ref.part.VertexColors = append(ref.part.VertexColors, ref.part.VertexColors[s])
		}
		if hasSkin {
			ref.part.Skin.Joints = append(ref.part.Skin.Joints, ref.part.Skin.Joints[s])
			ref.part.Skin.Weights = append(ref.part.Skin.Weights, ref.part.Skin.Weights[s])
		}
	}

	out := make([]uint32, 0, len(origTris)*3+len(tris)*3)
	for _, tr := range origTris {
		out = append(out, uint32(tr[0]), uint32(tr[1]), uint32(tr[2]))
	}
	for _, tr := range tris {
		out = append(out, base+uint32(tr[0]), base+uint32(tr[1]), base+uint32(tr[2]))
	}
	if len(origTris) == meshfaces.Triangles(m) {
		m.Faces = meshfaces.Extend(m.Faces, len(origTris), slices.Repeat([]uint32{4}, len(tris)/2)...)
	}
	m.Indices = out
	return span * rows
}

// GridFillGLB loads inPath, grid-fills its open boundary loops according to opts, and writes the result atomically to outPath as GLB.
func GridFillGLB(inPath, outPath string, opts GridFillOptions) (GridFillReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return GridFillReport{}, errors.New("gridfill: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return GridFillReport{}, errors.New("gridfill: output path is required")
	}
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return GridFillReport{}, fmt.Errorf("gridfill: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return GridFillReport{}, fmt.Errorf("gridfill: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return GridFillReport{}, fmt.Errorf("gridfill: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return GridFillReport{}, fmt.Errorf("gridfill: load %s: %s", inPath, d.Message)
			}
		}
		return GridFillReport{}, fmt.Errorf("gridfill: load %s: empty scene", inPath)
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	rep, err := GridFillBuilt(sc.Built, opts)
	if err != nil {
		return GridFillReport{}, err
	}
	rep.Warnings = scenefbx.ShapesDropped(sc.Built, anims, inPath, "gridfill")
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
	if err != nil {
		return GridFillReport{}, fmt.Errorf("gridfill: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return GridFillReport{}, fmt.Errorf("gridfill: mkdir: %w", err)
	}
	if err := mbrgWriteFileAtomic(outPath, glb); err != nil {
		return GridFillReport{}, fmt.Errorf("gridfill: write %s: %w", outPath, err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}
