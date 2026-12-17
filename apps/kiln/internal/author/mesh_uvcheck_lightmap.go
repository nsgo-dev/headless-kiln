package author

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

const (
	// MaxLightmapCheckResolution bounds -lightmap-res and the resolution search, since every measurement holds a texel grid of that size.
	MaxLightmapCheckResolution = 4096
	// DefaultLightmapMinGutterPx is the default number of texels no chart samples that must separate any two charts.
	DefaultLightmapMinGutterPx = 2
	// DefaultLightmapMinChartPx is the default smallest chart side, in texels, that still gets a texel of its own.
	DefaultLightmapMinChartPx = 1

	lmqaMinSearchResolution = 8
	lmqaSnapEpsTexels       = 1e-3
)

// MeshLightmapUVReport is one mesh's lightmap UV layout measured at the target lightmap resolution.
type MeshLightmapUVReport struct {
	Mesh   string `json:"mesh"`
	Object string `json:"object,omitempty"`
	HasUVs bool   `json:"hasUVs"`
	Charts int    `json:"charts"`
	// WorstGutterPx is the fewest texels between the bilinear footprints of two charts; nil when fewer than two charts land on the lightmap.
	WorstGutterPx         *int `json:"worstGutterPx,omitempty"`
	OverlappingChartPairs int  `json:"overlappingChartPairs"`
	SmallCharts           int  `json:"smallCharts"`
	ChartsOutsideUnitBox  int  `json:"chartsOutsideUnitBox"`
	UnsnappedCharts       int  `json:"unsnappedCharts,omitempty"`
	// MinResolution is the smallest power-of-two resolution up to MaxLightmapCheckResolution at which WorstGutterPx reaches the minimum gutter, or 0 when none does.
	MinResolution int  `json:"minResolution"`
	Pass          bool `json:"pass"`
}

// lmqaTri is one non-degenerate lightmap UV triangle of a mesh and the chart it belongs to.
type lmqaTri struct {
	uv    [3][2]float64
	chart int32
}

// lmqaMesh is one lightmapped mesh: the parts one drawable draws, sharing one lightmap.
type lmqaMesh struct {
	name, object string
	hasUVs       bool
	charts       int
	tris         []lmqaTri
	bounds       [][4]float64 // per chart UV min u, min v, max u, max v
}

// lmqaCollectMeshes gathers each drawable's triangles in UV channel ch, labelled by UV island, once per distinct mesh: drawables that draw the same parts are instances of one mesh.
func lmqaCollectMeshes(b *scenemodel.Built, ch int, objects map[string]bool) []lmqaMesh {
	var out []lmqaMesh
	seen := map[string]bool{}
	for _, d := range b.Drawables {
		if d == nil || len(d.Parts) == 0 || (objects != nil && !objects[d.Object]) {
			continue
		}
		key := fmt.Sprint(len(d.Parts))
		for pi := range d.Parts {
			key += fmt.Sprintf(",%d", d.Parts[pi].MeshID)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		m := lmqaMesh{object: d.Object, hasUVs: true}
		if d.Node != nil {
			m.name = d.Node.Name
		}
		if m.name == "" {
			m.name = d.Object
		}
		anyGeom := false
		for pi := range d.Parts {
			mesh := &d.Parts[pi].Mesh
			n := len(mesh.Positions)
			if n == 0 {
				continue
			}
			anyGeom = true
			uvs := mesh.UVs
			if ch == 1 {
				uvs = mesh.UV2s
			}
			if len(uvs) != n || (len(mesh.Indices) > 0 && slices.ContainsFunc(mesh.Indices, func(i uint32) bool { return int(i) >= n })) {
				m.hasUVs = false
				continue
			}
			island, count := scene.UVIslands(uvs, mesh.Indices)
			nt := n / 3
			if len(mesh.Indices) > 0 {
				nt = len(mesh.Indices) / 3
			}
			for t := range nt {
				var idx [3]int
				for k := range 3 {
					if len(mesh.Indices) > 0 {
						idx[k] = int(mesh.Indices[3*t+k])
					} else {
						idx[k] = 3*t + k
					}
				}
				tr := lmqaTri{chart: int32(m.charts + island[idx[0]])}
				ok := true
				for k, v := range idx {
					tr.uv[k] = [2]float64{float64(uvs[v].X), float64(uvs[v].Y)}
					ok = ok && muvcIsFinite(tr.uv[k][0]) && muvcIsFinite(tr.uv[k][1])
				}
				if !ok || math.Abs(muvcSignedArea(tr.uv)) < muvcDegenerateEps {
					continue
				}
				m.tris = append(m.tris, tr)
			}
			m.charts += count
		}
		if !anyGeom {
			continue
		}
		m.bounds = make([][4]float64, m.charts)
		for i := range m.bounds {
			m.bounds[i] = [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		}
		for _, t := range m.tris {
			bb := &m.bounds[t.chart]
			for _, p := range t.uv {
				bb[0], bb[1] = min(bb[0], p[0]), min(bb[1], p[1])
				bb[2], bb[3] = max(bb[2], p[0]), max(bb[3], p[1])
			}
		}
		out = append(out, m)
	}
	return out
}

func muvcSignedArea(p [3][2]float64) float64 {
	return 0.5 * ((p[1][0]-p[0][0])*(p[2][1]-p[0][1]) - (p[1][1]-p[0][1])*(p[2][0]-p[0][0]))
}

// lmqaGrid holds the texel buffers one measurement fills, reused across resolutions.
type lmqaGrid struct {
	owner []int32 // chart that writes the texel, -1 for none
	label []int32 // chart whose bilinear footprint reaches the texel, or the nearest one after the search
	dist  []int32
	queue []int32
}

func (g *lmqaGrid) reset(n int) {
	if cap(g.owner) < n {
		g.owner, g.label, g.dist = make([]int32, n), make([]int32, n), make([]int32, n)
	}
	g.owner, g.label, g.dist = g.owner[:n], g.label[:n], g.dist[:n]
	for i := range n {
		g.owner[i], g.label[i], g.dist[i] = -1, -1, -1
	}
	g.queue = g.queue[:0]
}

// lmqaMeasure rasterises m's charts conservatively into a res x res lightmap and returns the fewest texels between two charts' bilinear footprints (-1 when fewer than two charts land on it) and the chart pairs that write a common texel.
//
// A chart writes every texel its triangles' interiors touch. Bilinear sampling at x reads texels floor(x-0.5) and floor(x-0.5)+1, so sampling anywhere inside a chart reads texel t exactly when the chart touches the open square (t-0.5, t+1.5)^2: its bilinear footprint. The gutter between two charts is the number of texels between their footprints along the Chebyshev (8-connected) metric, found by a multi-source breadth-first search from every footprint at once; the smallest sum of distances where two fronts meet is the exact smallest gap.
func lmqaMeasure(m *lmqaMesh, res int, g *lmqaGrid) (int, [][2]int32) {
	g.reset(res * res)
	fr := float64(res)
	worst := math.MaxInt32
	pairSet := map[[2]int32]bool{}
	note := func(a, b int32) {
		if a > b {
			a, b = b, a
		}
		pairSet[[2]int32{a, b}] = true
	}
	for i := range m.tris {
		t := &m.tris[i]
		px := lmqaMakePxTri(t, fr)
		x0 := max(0, int(math.Floor(px.bb.minU-1.5)))
		x1 := min(res-1, int(math.Ceil(px.bb.maxU+0.5)))
		y0 := max(0, int(math.Floor(px.bb.minV-1.5)))
		y1 := min(res-1, int(math.Ceil(px.bb.maxV+0.5)))
		for y := y0; y <= y1; y++ {
			fy := float64(y)
			for x := x0; x <= x1; x++ {
				fx := float64(x)
				if !px.touches(fx-0.5, fy-0.5, fx+1.5, fy+1.5) {
					continue
				}
				k := y*res + x
				switch l := g.label[k]; {
				case l < 0:
					g.label[k] = t.chart
				case l != t.chart:
					worst = 0
				}
				if !px.touches(fx, fy, fx+1, fy+1) {
					continue
				}
				switch o := g.owner[k]; {
				case o < 0:
					g.owner[k] = t.chart
				case o != t.chart:
					note(o, t.chart)
				}
			}
		}
	}
	pairs := make([][2]int32, 0, len(pairSet))
	for p := range pairSet {
		pairs = append(pairs, p)
	}
	slices.SortFunc(pairs, func(a, b [2]int32) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})

	first := int32(-1)
	many := false
	for k, l := range g.label {
		if l < 0 {
			continue
		}
		if first < 0 {
			first = l
		} else if l != first {
			many = true
		}
		g.dist[k] = 0
		g.queue = append(g.queue, int32(k))
	}
	if !many {
		return -1, pairs
	}
	if worst == 0 {
		return 0, pairs
	}
	for head := 0; head < len(g.queue); head++ {
		p := int(g.queue[head])
		dp := g.dist[p]
		// Every pair met from here on is at least 2*dp-1 texels apart.
		if int(2*dp-1) >= worst {
			break
		}
		px, py := p%res, p/res
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				qx, qy := px+dx, py+dy
				if (dx == 0 && dy == 0) || qx < 0 || qy < 0 || qx >= res || qy >= res {
					continue
				}
				q := qy*res + qx
				if g.dist[q] < 0 {
					g.dist[q], g.label[q] = dp+1, g.label[p]
					g.queue = append(g.queue, int32(q))
				} else if g.label[q] != g.label[p] {
					worst = min(worst, int(dp+g.dist[q]))
				}
			}
		}
	}
	return worst, pairs
}

// lmqaPxTri is a lightmap triangle in texel units, set up to test against axis-aligned squares.
type lmqaPxTri struct {
	bb   muvcTri2D
	edge [3][3]float64 // inward normal x, y and offset of each edge, scaled to unit length
}

func lmqaMakePxTri(t *lmqaTri, res float64) lmqaPxTri {
	p := [3][2]float64{
		{t.uv[0][0] * res, t.uv[0][1] * res},
		{t.uv[1][0] * res, t.uv[1][1] * res},
		{t.uv[2][0] * res, t.uv[2][1] * res},
	}
	if muvcSignedArea(p) < 0 {
		p[1], p[2] = p[2], p[1]
	}
	out := lmqaPxTri{bb: muvcMakeTri2D(p[0], p[1], p[2])}
	for i := range 3 {
		a, b := p[i], p[(i+1)%3]
		nx, ny := a[1]-b[1], b[0]-a[0]
		l := math.Hypot(nx, ny)
		nx, ny = nx/l, ny/l
		out.edge[i] = [3]float64{nx, ny, nx*a[0] + ny*a[1]}
	}
	return out
}

// touches reports whether the open interiors of t and the square [x0,x1]x[y0,y1] meet, by the separating axis test over the square's two axes and the triangle's three edge normals, so a chart edge lying on a texel boundary, within the UV overlap tolerance, does not reach the texel beyond it.
func (t *lmqaPxTri) touches(x0, y0, x1, y1 float64) bool {
	if t.bb.maxU <= x0+muvcOverlapMaxTol || t.bb.minU >= x1-muvcOverlapMaxTol || t.bb.maxV <= y0+muvcOverlapMaxTol || t.bb.minV >= y1-muvcOverlapMaxTol {
		return false
	}
	for _, e := range t.edge {
		x, y := x0, y0
		if e[0] > 0 {
			x = x1
		}
		if e[1] > 0 {
			y = y1
		}
		if e[0]*x+e[1]*y-e[2] <= muvcOverlapMaxTol {
			return false
		}
	}
	return true
}

// lmqaMinResolution returns the smallest power-of-two resolution up to MaxLightmapCheckResolution whose worst gutter reaches minGutter, or 0 when none does. Texel alignment makes gutters grow unevenly with resolution, so each candidate is measured. When the gutter measured at res fails, the search skips the resolutions it rules out: footprints reach at most 1.5 texels past a chart on each side, so the real gap at res is at most gutter+3 texels, and a gutter never exceeds the real gap less one.
func lmqaMinResolution(m *lmqaMesh, res, gutter, minGutter int, g *lmqaGrid) int {
	start := lmqaMinSearchResolution
	if gutter >= 0 && gutter < minGutter {
		for start < MaxLightmapCheckResolution && float64(gutter+3)*float64(start)/float64(res)-1 < float64(minGutter) {
			start *= 2
		}
	}
	for r := start; r <= MaxLightmapCheckResolution; r *= 2 {
		if gw, _ := lmqaMeasure(m, r, g); gw < 0 || gw >= minGutter {
			return r
		}
	}
	return 0
}

// lmqaChartsOverlap reports whether charts a and b of m overlap in UV space, which no lightmap resolution separates.
func lmqaChartsOverlap(m *lmqaMesh, a, b int32) bool {
	for i := range m.tris {
		if m.tris[i].chart != a {
			continue
		}
		ta := muvcMakeTri2D(m.tris[i].uv[0], m.tris[i].uv[1], m.tris[i].uv[2])
		for j := range m.tris {
			if m.tris[j].chart != b {
				continue
			}
			tb := muvcMakeTri2D(m.tris[j].uv[0], m.tris[j].uv[1], m.tris[j].uv[2])
			if ta.maxU <= tb.minU || tb.maxU <= ta.minU || ta.maxV <= tb.minV || tb.maxV <= ta.minV {
				continue
			}
			if muvcTrisOverlap2D(&ta, &tb) {
				return true
			}
		}
	}
	return false
}

// lmqaSnapped reports whether the chart bounds bb lie on Unreal Engine's lightmap texel grid for resolution res. Lightmass pads every lightmap with one texel on each side, so a chart edge falls on a texel boundary when u*(res-2) is whole: "1 / Target Lightmap Texture Resolution = Texel Grid Spacing ... UE4 uses a pixel for padding meaning that we need to subtract one from each side" (Unreal Engine documentation, Understanding Lightmapping in Unreal Engine, Contiguous UVs and Padding; its example gives 1/62 for 64). That page documents no half-texel offset.
func lmqaSnapped(bb [4]float64, res int) bool {
	s := float64(res - 2)
	for _, c := range bb {
		v := c * s
		if math.Abs(v-math.Round(v)) > lmqaSnapEpsTexels {
			return false
		}
	}
	return true
}

// checkLightmapUV measures every mesh of b in channel ch at opts.LightmapRes, or only those of objects when it is not nil, and returns their reports and the violations they raise.
func checkLightmapUV(b *scenemodel.Built, ch int, opts MeshUVCheckOptions, objects map[string]bool) ([]MeshLightmapUVReport, []string) {
	res := opts.LightmapRes
	var g lmqaGrid
	var reports []MeshLightmapUVReport
	var violations []string
	for _, m := range lmqaCollectMeshes(b, ch, objects) {
		r := MeshLightmapUVReport{Mesh: m.name, Object: m.object, HasUVs: m.hasUVs, Charts: m.charts}
		var v []string
		if !m.hasUVs {
			v = append(v, fmt.Sprintf("mesh %s: UV channel %d is missing", m.name, ch))
		} else {
			gutter, pairs := lmqaMeasure(&m, res, &g)
			if gutter >= 0 {
				r.WorstGutterPx = &gutter
			}
			r.OverlappingChartPairs = len(pairs)
			for _, bb := range m.bounds {
				if math.IsInf(bb[0], 1) {
					continue
				}
				if min(bb[2]-bb[0], bb[3]-bb[1])*float64(res) < float64(opts.MinChartPx) {
					r.SmallCharts++
				}
				if bb[0] < -muvcUnitBoxEps || bb[1] < -muvcUnitBoxEps || bb[2] > 1+muvcUnitBoxEps || bb[3] > 1+muvcUnitBoxEps {
					r.ChartsOutsideUnitBox++
				}
				if opts.RequireTexelSnap && !lmqaSnapped(bb, res) {
					r.UnsnappedCharts++
				}
			}
			if !slices.ContainsFunc(pairs, func(p [2]int32) bool { return lmqaChartsOverlap(&m, p[0], p[1]) }) {
				r.MinResolution = lmqaMinResolution(&m, res, gutter, opts.MinGutterPx, &g)
			}
			if gutter >= 0 && gutter < opts.MinGutterPx {
				v = append(v, fmt.Sprintf("mesh %s: worst chart gutter %d px < min-gutter-px %d at %d px%s", m.name, gutter, opts.MinGutterPx, res, lmqaSuggestion(r.MinResolution)))
			}
			if r.OverlappingChartPairs > 0 {
				v = append(v, fmt.Sprintf("mesh %s: %d chart pairs share texels at %d px", m.name, r.OverlappingChartPairs, res))
			}
			if r.SmallCharts > 0 {
				v = append(v, fmt.Sprintf("mesh %s: %d charts smaller than %d px at %d px", m.name, r.SmallCharts, opts.MinChartPx, res))
			}
			if r.ChartsOutsideUnitBox > 0 {
				v = append(v, fmt.Sprintf("mesh %s: %d charts outside [0,1]", m.name, r.ChartsOutsideUnitBox))
			}
			if r.UnsnappedCharts > 0 {
				v = append(v, fmt.Sprintf("mesh %s: %d charts not snapped to the %d px texel grid", m.name, r.UnsnappedCharts, res))
			}
		}
		r.Pass = len(v) == 0
		reports = append(reports, r)
		violations = append(violations, v...)
	}
	return reports, violations
}

func lmqaSuggestion(minRes int) string {
	if minRes == 0 {
		return fmt.Sprintf(" (no resolution up to %d px is enough)", MaxLightmapCheckResolution)
	}
	return fmt.Sprintf(" (min lightmap resolution %d px)", minRes)
}

// LightmapUVFindings holds the meshes of b to a lightmap of res texels per side in TEXCOORD_1, for kiln check -lightmap-res: gutters under minGutterPx, charts sharing texels and charts outside [0,1] are errors, charts under a texel warnings. A model file checks every mesh (static nil) and a missing TEXCOORD_1 is an error; a scene checks the objects in static, those kiln bake lightmaps, and a missing TEXCOORD_1 is a warning since kiln bake unwraps one itself. locate, when not nil, places an object in file.
func LightmapUVFindings(file string, b *scenemodel.Built, res, minGutterPx int, static map[string]bool, locate func(object string) (field string, line, col int)) []diag.Diagnostic {
	if b == nil || res <= 0 {
		return nil
	}
	opts := MeshUVCheckOptions{UVChannel: 1, LightmapRes: res, MinGutterPx: minGutterPx, MinChartPx: DefaultLightmapMinChartPx}
	reports, _ := checkLightmapUV(b, 1, opts, static)
	var ds []diag.Diagnostic
	for _, r := range reports {
		add := func(sev, code, msg, fix string) {
			d := diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageScene, File: file, Object: r.Object, Message: msg, Fix: fix}
			if locate != nil && r.Object != "" {
				d.Field, d.Line, d.Column = locate(r.Object)
			}
			ds = append(ds, d)
		}
		regen := fmt.Sprintf("regenerate them with kiln lightmapuv -resolution %d -margin %d", res, max(4, minGutterPx+2))
		if !r.HasUVs {
			sev := diag.Error
			if static != nil {
				sev = diag.Warning
			}
			add(sev, diag.CodeLightmapUVMissing, fmt.Sprintf("mesh %s has no lightmap UVs (TEXCOORD_1)", r.Mesh), regen)
			continue
		}
		if r.WorstGutterPx != nil && *r.WorstGutterPx < minGutterPx {
			fix := regen
			if r.MinResolution > 0 {
				fix = fmt.Sprintf("give it a lightmap of at least %d px, or %s", r.MinResolution, regen)
			}
			add(diag.Error, diag.CodeLightmapUVGutter, fmt.Sprintf("mesh %s: two lightmap charts are %d px apart at %d px, under %d px, so they bleed into each other", r.Mesh, *r.WorstGutterPx, res, minGutterPx), fix)
		}
		if r.OverlappingChartPairs > 0 {
			add(diag.Error, diag.CodeLightmapUVOverlap, fmt.Sprintf("mesh %s: %d pairs of lightmap charts write the same texels at %d px", r.Mesh, r.OverlappingChartPairs, res), regen)
		}
		if r.ChartsOutsideUnitBox > 0 {
			add(diag.Error, diag.CodeLightmapUVOutside, fmt.Sprintf("mesh %s: %d lightmap charts reach outside [0,1]", r.Mesh, r.ChartsOutsideUnitBox), regen)
		}
		if r.SmallCharts > 0 {
			add(diag.Warning, diag.CodeLightmapUVSmallChart, fmt.Sprintf("mesh %s: %d lightmap charts are narrower than a texel at %d px", r.Mesh, r.SmallCharts, res), "raise the lightmap resolution or merge the charts")
		}
	}
	return ds
}

// LightmapStaticObjects returns the ids of the objects in visible layers of sc that set lightmap: {static: true}, the objects kiln bake lightmaps; it is empty, not nil, when there are none.
func LightmapStaticObjects(sc *scene.Scene) map[string]bool {
	out := map[string]bool{}
	if sc == nil || sc.Doc == nil {
		return out
	}
	for li := range sc.Doc.Layers {
		l := &sc.Doc.Layers[li]
		if l.Visible != nil && !*l.Visible {
			continue
		}
		sceneformat.WalkObjects(l.Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if o.Lightmap != nil && o.Lightmap.Static {
				out[o.ID] = true
			}
			return true
		})
	}
	return out
}
