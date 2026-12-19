package scenevetclinic

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// HotspotIslandSource selects how MapBuiltHotspots splits each mesh part into islands.
type HotspotIslandSource string

const (
	// HotspotIslandsPlanar groups adjacent triangles whose normals agree within a few degrees, as trim map does.
	HotspotIslandsPlanar HotspotIslandSource = "planar"
	// HotspotIslandsUV keeps the part's existing UV islands and their layout, moving each one whole.
	HotspotIslandsUV HotspotIslandSource = "uv"
)

// HotspotOptions tunes MapBuiltHotspots.
type HotspotOptions struct {
	// Islands is the island source; empty means planar.
	Islands HotspotIslandSource
	// Tags limits the candidate rects to those carrying at least one of these tags; empty allows every rect.
	Tags []string
	// Margin is the texels kept clear inside every rect edge; negative uses each strip's padding, else the sheet's.
	Margin float64
}

// HotspotIsland reports where one island landed.
type HotspotIsland struct {
	Part      string  `json:"part"`
	Island    int     `json:"island"`
	Triangles int     `json:"triangles"`
	Area      float64 `json:"area"`
	// Length and Breadth are the island's world extents in metres along its long and short axes.
	Length  float64 `json:"length"`
	Breadth float64 `json:"breadth"`
	Rect    string  `json:"rect,omitempty"`
	// Rotation is the in-plane turn in degrees from the island's source frame into the sheet.
	Rotation float64 `json:"rotation"`
	// Tiled names the rect axes the island may run past ("u", "v" or "uv").
	Tiled string `json:"tiled,omitempty"`
	// Scale is the island's texel density over the sheet's target density, and ScaleError its distance from 1.
	Scale       float64 `json:"scale"`
	ScaleError  float64 `json:"scaleError"`
	AspectError float64 `json:"aspectError"`
	// Density is the texels per metre the island was given.
	Density float64    `json:"density"`
	UV      [4]float64 `json:"uv"`
}

// HotspotRectStats counts what landed on one rect.
type HotspotRectStats struct {
	Name      string   `json:"name"`
	Tags      []string `json:"tags,omitempty"`
	U0        float64  `json:"u0"`
	V0        float64  `json:"v0"`
	U1        float64  `json:"u1"`
	V1        float64  `json:"v1"`
	TileU     bool     `json:"tileU,omitempty"`
	TileV     bool     `json:"tileV,omitempty"`
	Islands   int      `json:"islands"`
	Triangles int      `json:"triangles"`
}

// HotspotReport summarizes MapBuiltHotspots.
type HotspotReport struct {
	Source string  `json:"source"`
	Width  float64 `json:"width"`
	Size   int     `json:"size"`
	// TargetDensity is the sheet's texels per metre, size over width.
	TargetDensity     float64            `json:"targetDensity"`
	TotalTriangles    int                `json:"totalTriangles"`
	MappedTriangles   int                `json:"mappedTriangles"`
	UnmappedTriangles int                `json:"unmappedTriangles,omitempty"`
	MaxScaleError     float64            `json:"maxScaleError"`
	MeanScaleError    float64            `json:"meanScaleError"`
	Rects             []HotspotRectStats `json:"rects"`
	Islands           []HotspotIsland    `json:"islands"`
}

// hotspotRect is a candidate rect in sheet UV units with its margin resolved.
type hotspotRect struct {
	index          int
	u0, v0, u1, v1 float64
	margin         float64
	tileU, tileV   bool
}

// hotspotFit is how one island sits in one rect.
type hotspotFit struct {
	rect                  int
	scale                 float64
	aspectErr, score      float64
	turned                bool
	tileLong, tileShort   bool
	availLong, availShort float64
}

// MapBuiltHotspots hotspots every island of the visible drawables in b (or objectID and its descendants when non-empty) onto spec's rects: each island goes to the rect whose aspect ratio and size at the sheet's texel density (size texels per width metres) fit it best, turned so its long axis runs along the rect's long axis, scaled uniformly to fill the rect inside the margin, and allowed past the rect only along an axis the rect tiles. Triangles no rect takes keep their UVs.
func MapBuiltHotspots(b *scenemodel.Built, objectID string, spec *TrimSheetSpec, opts HotspotOptions) (HotspotReport, error) {
	if b == nil {
		return HotspotReport{}, errors.New("trim hotspot: nil built scene")
	}
	if spec == nil {
		return HotspotReport{}, errors.New("trim hotspot: nil trim sheet spec")
	}
	source := opts.Islands
	if source == "" {
		source = HotspotIslandsPlanar
	}
	if source != HotspotIslandsPlanar && source != HotspotIslandsUV {
		return HotspotReport{}, fmt.Errorf("trim hotspot: unknown island source %q (want planar or uv)", source)
	}
	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) {
		return HotspotReport{}, fmt.Errorf("trim hotspot: margin must be finite, got %v", opts.Margin)
	}
	norm := *spec
	norm.Strips = slices.Clone(spec.Strips)
	if err := normalizeTrimSheetSpec(&norm); err != nil {
		return HotspotReport{}, fmt.Errorf("trim hotspot: %w", err)
	}

	wantTags := make([]string, 0, len(opts.Tags))
	for _, t := range opts.Tags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			wantTags = append(wantTags, t)
		}
	}
	rep := HotspotReport{
		Source:        string(source),
		Width:         norm.Width,
		Size:          norm.Size,
		TargetDensity: scenecore3.Round4Topo(float64(norm.Size) / norm.Width),
		Rects:         make([]HotspotRectStats, len(norm.Strips)),
		Islands:       []HotspotIsland{},
	}
	var rects []hotspotRect
	for i, st := range norm.Strips {
		rep.Rects[i] = HotspotRectStats{Name: st.Name, Tags: st.Tags, U0: st.U0, V0: st.V0, U1: st.U1, V1: st.V1, TileU: st.TileU, TileV: st.TileV}
		if len(wantTags) > 0 && !slices.ContainsFunc(st.Tags, func(t string) bool { return slices.Contains(wantTags, t) }) {
			continue
		}
		px := norm.Padding
		if st.Padding != nil {
			px = *st.Padding
		}
		if opts.Margin >= 0 {
			px = opts.Margin
		}
		m := min(px/float64(norm.Size), 0.49*min(st.U1-st.U0, st.V1-st.V0))
		rects = append(rects, hotspotRect{index: i, u0: st.U0, v0: st.V0, u1: st.U1, v1: st.V1, margin: m, tileU: st.TileU, tileV: st.TileV})
	}
	if len(rects) == 0 {
		return HotspotReport{}, fmt.Errorf("trim hotspot: no rect carries any of the tags %s", strings.Join(wantTags, ", "))
	}

	refs, err := collectTrimParts(b, objectID)
	if err != nil {
		return HotspotReport{}, fmt.Errorf("trim hotspot: %w", err)
	}

	var sumErr float64
	mapped := 0
	for _, ref := range refs {
		p := &ref.d.Parts[ref.pi]
		src := ref.src
		pos, tri, normals, areas, edges := sceneuvproject.ExtractWeldedMesh(src, ref.srcWM)
		triCount := len(tri)
		if triCount == 0 {
			continue
		}
		indexed := len(src.Indices) >= 3
		corner := func(t, k int) int {
			if indexed {
				return int(src.Indices[t*3+k])
			}
			return t*3 + k
		}
		cornerUV := trimExistingCornerUVs(p, src, triCount)

		// Each island's triangles and the source-frame 2D position, in metres, of each of their corners.
		var islandTris [][]int
		local := make([][2]float64, triCount*3)
		switch source {
		case HotspotIslandsPlanar:
			chartTris, chartNormals := trimPlanarCharts(tri, normals, areas, edges)
			for ci, tris := range chartTris {
				uAxis, vUp := trimChartBasis(chartNormals[ci])
				for _, t := range tris {
					for k := range 3 {
						var pt [3]float64
						if vi := corner(t, k); vi < len(pos) {
							pt = pos[vi]
						}
						local[t*3+k] = [2]float64{sceneuvproject.UvDot3(pt, uAxis), sceneuvproject.UvDot3(pt, vUp)}
					}
				}
			}
			islandTris = chartTris
		case HotspotIslandsUV:
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				return HotspotReport{}, fmt.Errorf("trim hotspot: %s has no UVs to take islands from; use planar islands", ref.partLabel)
			}
			vertIsland, n := sceneuvpack.UVIslands(p.Mesh.UVs, p.Mesh.Indices)
			islandTris = make([][]int, n)
			for t := range triCount {
				if isl := vertIsland[corner(t, 0)]; isl >= 0 {
					islandTris[isl] = append(islandTris[isl], t)
				}
			}
			for _, tris := range islandTris {
				var worldArea, uvArea float64
				for _, t := range tris {
					worldArea += areas[t]
					a, b, c := cornerUV[t*3], cornerUV[t*3+1], cornerUV[t*3+2]
					uvArea += 0.5 * math.Abs((b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]))
				}
				k := 0.0
				if uvArea > 1e-14 {
					k = math.Sqrt(worldArea / uvArea)
				}
				for _, t := range tris {
					for c := range 3 {
						uv := cornerUV[t*3+c]
						// V runs down the image; flip it so the source frame is right-handed like the planar one.
						local[t*3+c] = [2]float64{uv[0] * k, -uv[1] * k}
					}
				}
			}
		}

		triGroup := make([]int, triCount)
		for ii, tris := range islandTris {
			if len(tris) == 0 {
				continue
			}
			var area float64
			pts := make([][2]float64, 0, len(tris)*3)
			for _, t := range tris {
				area += areas[t]
				pts = append(pts, local[t*3], local[t*3+1], local[t*3+2])
				triGroup[t] = -(ii + 1)
			}
			rep.TotalTriangles += len(tris)
			isl := HotspotIsland{Part: ref.partLabel, Island: ii, Triangles: len(tris), Area: scenecore3.Round4Topo(area)}

			axis := hotspotLongAxis(pts)
			perp := [2]float64{-axis[1], axis[0]}
			minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
			for _, q := range pts {
				x, y := q[0]*axis[0]+q[1]*axis[1], q[0]*perp[0]+q[1]*perp[1]
				minX, maxX, minY, maxY = min(minX, x), max(maxX, x), min(minY, y), max(maxY, y)
			}
			long, short := maxX-minX, maxY-minY
			isl.Length, isl.Breadth = scenecore3.Round4Topo(long), scenecore3.Round4Topo(short)

			fit, ok := hotspotBestFit(rects, long, short, norm.Width)
			if !ok {
				rep.UnmappedTriangles += len(tris)
				rep.Islands = append(rep.Islands, isl)
				continue
			}
			r := rects[fit.rect]
			rep.MappedTriangles += len(tris)
			rep.Rects[r.index].Islands++
			rep.Rects[r.index].Triangles += len(tris)

			// UV units per source metre at the chosen scale.
			k := fit.scale / norm.Width
			offLong, offShort := 0.0, 0.0
			if !fit.tileLong {
				offLong = 0.5 * (fit.availLong - long*k)
			}
			if !fit.tileShort {
				offShort = 0.5 * (fit.availShort - short*k)
			}
			uLo, vLo, uHi, vHi := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			for _, t := range tris {
				triGroup[t] = ii
				for c := range 3 {
					q := local[t*3+c]
					x, y := q[0]*axis[0]+q[1]*axis[1], q[0]*perp[0]+q[1]*perp[1]
					var u, v float64
					if fit.turned {
						// A quarter turn: the long axis runs up the image, the short axis right to left.
						u = r.u0 + r.margin + offShort + (maxY-y)*k
						v = r.v1 - r.margin - offLong - (x-minX)*k
					} else {
						u = r.u0 + r.margin + offLong + (x-minX)*k
						v = r.v1 - r.margin - offShort - (y-minY)*k
					}
					cornerUV[t*3+c] = [2]float64{u, v}
					uLo, uHi, vLo, vHi = min(uLo, u), max(uHi, u), min(vLo, v), max(vHi, v)
				}
			}

			rot := -math.Atan2(axis[1], axis[0]) * 180 / math.Pi
			if fit.turned {
				rot += 90
			}
			for rot <= -180 {
				rot += 360
			}
			for rot > 180 {
				rot -= 360
			}
			isl.Rect = norm.Strips[r.index].Name
			isl.Rotation = scenecore3.Round4Topo(rot)
			isl.Tiled = hotspotTiledAxes(r)
			isl.Scale = scenecore3.Round4Topo(fit.scale)
			isl.ScaleError = scenecore3.Round4Topo(math.Abs(fit.scale - 1))
			isl.AspectError = scenecore3.Round4Topo(fit.aspectErr)
			isl.Density = scenecore3.Round4Topo(fit.scale * float64(norm.Size) / norm.Width)
			isl.UV = [4]float64{scenecore3.Round4Topo(uLo), scenecore3.Round4Topo(vLo), scenecore3.Round4Topo(uHi), scenecore3.Round4Topo(vHi)}
			rep.Islands = append(rep.Islands, isl)
			rep.MaxScaleError = max(rep.MaxScaleError, isl.ScaleError)
			sumErr += math.Abs(fit.scale - 1)
			mapped++
		}

		if err := ref.writeUV(cornerUV, triGroup); err != nil {
			return HotspotReport{}, fmt.Errorf("trim hotspot: %w", err)
		}
	}
	if mapped > 0 {
		rep.MeanScaleError = scenecore3.Round4Topo(sumErr / float64(mapped))
	}
	return rep, nil
}

// hotspotLongAxis is the unit direction of the long side of pts' smallest-area bounding rectangle, pointing towards +x (or +y when vertical); of a square's two sides it takes the one nearer the x axis.
func hotspotLongAxis(pts [][2]float64) [2]float64 {
	c, s := scenemesh.MinAreaRectAngle(pts)
	e1, e2 := [2]float64{c, s}, [2]float64{-s, c}
	extent := func(e [2]float64) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range pts {
			d := p[0]*e[0] + p[1]*e[1]
			lo, hi = min(lo, d), max(hi, d)
		}
		return hi - lo
	}
	l1, l2 := extent(e1), extent(e2)
	axis := e1
	switch tol := 1e-6 * max(l1, l2); {
	case l2 > l1+tol:
		axis = e2
	case math.Abs(l2-l1) <= tol && math.Abs(e2[0]) > math.Abs(e1[0])+1e-9:
		axis = e2
	}
	if axis[0] < -1e-9 || (math.Abs(axis[0]) <= 1e-9 && axis[1] < 0) {
		axis = [2]float64{-axis[0], -axis[1]}
	}
	return axis
}

// hotspotBestFit picks the rect that best fits an island long by short metres at the sheet's density: the lowest sum of the aspect-ratio error and the scale error (both as log ratios), the earlier rect on ties.
func hotspotBestFit(rects []hotspotRect, long, short, width float64) (hotspotFit, bool) {
	const eps = 1e-9
	if long <= eps {
		return hotspotFit{}, false
	}
	best, found := hotspotFit{}, false
	for ri, r := range rects {
		w, h := r.u1-r.u0-2*r.margin, r.v1-r.v0-2*r.margin
		if w <= eps || h <= eps {
			continue
		}
		f := hotspotFit{rect: ri}
		f.turned = h > w
		if f.turned {
			f.availLong, f.availShort = h, w
			f.tileLong, f.tileShort = r.tileV, r.tileU
		} else {
			f.availLong, f.availShort = w, h
			f.tileLong, f.tileShort = r.tileU, r.tileV
		}
		// The scale that fills the rect along each axis it does not tile, in multiples of the target density.
		f.scale = math.Inf(1)
		if !f.tileLong {
			f.scale = min(f.scale, f.availLong*width/long)
		}
		if !f.tileShort && short > eps {
			f.scale = min(f.scale, f.availShort*width/short)
		}
		if math.IsInf(f.scale, 1) {
			f.scale = 1
		}
		islandAspect := long / max(short, eps)
		rectAspect := f.availLong / f.availShort
		switch {
		case f.tileLong && f.tileShort:
			f.aspectErr = 0
		case f.tileLong:
			// A strip tiling along its length takes any island at least as elongated as itself.
			f.aspectErr = max(0, math.Log(rectAspect/islandAspect))
		case f.tileShort:
			f.aspectErr = max(0, math.Log(islandAspect/rectAspect))
		default:
			f.aspectErr = math.Abs(math.Log(islandAspect / rectAspect))
		}
		f.score = f.aspectErr + math.Abs(math.Log(f.scale))
		if !found || f.score < best.score-1e-12 {
			best, found = f, true
		}
	}
	return best, found
}

func hotspotTiledAxes(r hotspotRect) string {
	switch {
	case r.tileU && r.tileV:
		return "uv"
	case r.tileU:
		return "u"
	case r.tileV:
		return "v"
	}
	return ""
}
