package sceneplanetgen

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func smallOptions() Options {
	o := DefaultOptions()
	o.Seed = 11
	o.TileRes = 8
	o.LODs = 3
	o.PreviewSize = 64
	return o
}

func build(t *testing.T, o Options) *Result {
	t.Helper()
	res, err := Build(o)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func toF64(p math3d.Vec3) [3]float64 { return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} }

// topEdges returns the vertex indices of the four edges of a tile mesh's top grid of cells x cells: south, north, west and east, each in order along the edge.
func topEdges(cells int) [4][]uint32 {
	side := cells + 1
	var e [4][]uint32
	for k := range side {
		e[0] = append(e[0], uint32(k))
		e[1] = append(e[1], uint32(cells*side+k))
		e[2] = append(e[2], uint32(k*side))
		e[3] = append(e[3], uint32(k*side+cells))
	}
	return e
}

// TestSharedEdgesMatchAtSameLOD holds that every vertex on a tile's edge, at every LOD, is bit-identical to a vertex of another tile, so tiles at the same LOD close up, across cube face seams too.
func TestSharedEdgesMatchAtSameLOD(t *testing.T) {
	o := smallOptions()
	res := build(t, o)
	for l := range o.LODs {
		cells := o.TileRes >> l
		owners := map[math3d.Vec3]map[string]bool{}
		for _, tile := range res.Tiles {
			for _, edge := range topEdges(cells) {
				for _, v := range edge {
					p := tile.LODs[l].Positions[v]
					if owners[p] == nil {
						owners[p] = map[string]bool{}
					}
					owners[p][tile.Info.ID] = true
				}
			}
		}
		crossFace := 0
		for p, ids := range owners {
			if len(ids) < 2 {
				t.Fatalf("LOD %d: edge vertex %v belongs to tile %v alone", l, p, ids)
			}
			faces := map[string]bool{}
			for id := range ids {
				faces[id[:2]] = true
			}
			if len(faces) > 1 {
				crossFace++
			}
		}
		if crossFace == 0 {
			t.Fatalf("LOD %d: no edge vertex is shared across cube faces", l)
		}
	}
	// Neighbours name each other back.
	byID := map[string]TileInfo{}
	for _, ti := range res.Manifest.Tiles {
		byID[ti.ID] = ti
	}
	for _, ti := range res.Manifest.Tiles {
		for _, nb := range []string{ti.Neighbors.North, ti.Neighbors.South, ti.Neighbors.East, ti.Neighbors.West} {
			back := byID[nb].Neighbors
			if !slices.Contains([]string{back.North, back.South, back.East, back.West}, ti.ID) {
				t.Fatalf("tile %s names %s as a neighbour, which does not name it back (%+v)", ti.ID, nb, back)
			}
		}
	}
}

// rayHit returns the distance along the ray to the nearest triangle of meshes it crosses (either side), using only each mesh's first tris[i] triangles.
func rayHit(orig, dir [3]float64, meshes []render3d.Mesh, tris []int) (float64, bool) {
	best, hit := math.Inf(1), false
	for mi, m := range meshes {
		for k := range tris[mi] {
			a := toF64(m.Positions[m.Indices[3*k]])
			b := toF64(m.Positions[m.Indices[3*k+1]])
			c := toF64(m.Positions[m.Indices[3*k+2]])
			e1, e2 := sub(b, a), sub(c, a)
			p := cross(dir, e2)
			det := dot(e1, p)
			if math.Abs(det) < 1e-12 {
				continue
			}
			inv := 1 / det
			s := sub(orig, a)
			u := dot(s, p) * inv
			if u < 0 || u > 1 {
				continue
			}
			q := cross(s, e1)
			v := dot(dir, q) * inv
			if v < 0 || u+v > 1 {
				continue
			}
			if tt := dot(e2, q) * inv; tt > 0 && tt < best {
				best, hit = tt, true
			}
		}
	}
	return best, hit
}

// TestSkirtsCoverLODCracks pairs every tile at LOD n with each neighbour at LOD n+1 and casts rays, from both sides and slanting down, through the middle of every gap the finer edge's extra vertices open against the coarser edge's chords. With the skirts every ray hits geometry at the gap; with the top surfaces alone some pass through, which shows the rays aim where the cracks are.
func TestSkirtsCoverLODCracks(t *testing.T) {
	o := smallOptions()
	o.Level = 1
	res := build(t, o)
	skirt := res.Manifest.SkirtDepth
	if skirt <= 0 {
		t.Fatalf("auto skirt depth = %v, want > 0", skirt)
	}
	byID := map[string]int{}
	for i, tile := range res.Tiles {
		byID[tile.Info.ID] = i
	}
	rays, covered, leaks := 0, 0, 0
	for _, fine := range res.Tiles {
		for _, nbID := range []string{fine.Info.Neighbors.North, fine.Info.Neighbors.South, fine.Info.Neighbors.East, fine.Info.Neighbors.West} {
			coarse := res.Tiles[byID[nbID]]
			for l := 0; l+1 < o.LODs; l++ {
				fm, cm := fine.LODs[l], coarse.LODs[l+1]
				coarseVerts := map[math3d.Vec3]bool{}
				for _, edge := range topEdges(o.TileRes >> (l + 1)) {
					for _, v := range edge {
						coarseVerts[cm.Positions[v]] = true
					}
				}
				for _, edge := range topEdges(o.TileRes >> l) {
					if !coarseVerts[fm.Positions[edge[0]]] || !coarseVerts[fm.Positions[edge[len(edge)-1]]] {
						continue
					}
					cell := length(sub(toF64(fm.Positions[edge[1]]), toF64(fm.Positions[edge[0]])))
					for k := 1; k < len(edge); k += 2 {
						p0, pm, p1 := toF64(fm.Positions[edge[k-1]]), toF64(fm.Positions[edge[k]]), toF64(fm.Positions[edge[k+1]])
						gapNormal := cross(sub(pm, p0), sub(p1, p0))
						if length(gapNormal) < 1e-6*cell*cell {
							continue
						}
						gapNormal = unit(gapNormal)
						g := scale([3]float64{p0[0] + pm[0] + p1[0], p0[1] + pm[1] + p1[1], p0[2] + pm[2] + p1[2]}, 1.0/3)
						radial := unit(g)
						for _, side := range []float64{1, -1} {
							dir := unit([3]float64{
								-side*0.8*gapNormal[0] - 0.6*radial[0],
								-side*0.8*gapNormal[1] - 0.6*radial[1],
								-side*0.8*gapNormal[2] - 0.6*radial[2],
							})
							reach := 3 * cell
							orig := sub(g, scale(dir, reach))
							rays++
							meshes := []render3d.Mesh{fm, cm}
							if d, ok := rayHit(orig, dir, meshes, []int{len(fm.Indices) / 3, len(cm.Indices) / 3}); ok && d <= reach+2*skirt {
								covered++
							} else {
								t.Errorf("%s LOD%d next to %s LOD%d: ray through the gap at %v leaks past the skirts", fine.Info.ID, l, coarse.Info.ID, l+1, g)
							}
							if d, ok := rayHit(orig, dir, meshes, []int{fine.TopTriangles[l], coarse.TopTriangles[l+1]}); !ok || d > reach+2*skirt {
								leaks++
							}
						}
					}
				}
			}
		}
	}
	if rays == 0 {
		t.Fatal("found no LOD cracks to test")
	}
	if leaks == 0 {
		t.Fatalf("none of %d rays leaks through the top surfaces alone, so the rays miss the cracks", rays)
	}
	t.Logf("%d rays through LOD gaps, %d covered by skirts, %d leak without them; skirt %.4g m", rays, covered, leaks, skirt)
}

// TestHeightsWithinRange holds every top-surface vertex between the radius and the radius plus the maximum elevation.
func TestHeightsWithinRange(t *testing.T) {
	o := smallOptions()
	o.Noise = NoiseRidged
	res := build(t, o)
	top := o.Radius + o.MaxElevation
	tol := top * 1e-6
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, tile := range res.Tiles {
		for l, m := range tile.LODs {
			for _, i := range m.Indices[:3*tile.TopTriangles[l]] {
				r := length(toF64(m.Positions[i]))
				lo, hi = math.Min(lo, r), math.Max(hi, r)
			}
		}
	}
	if lo < o.Radius-tol || hi > top+tol {
		t.Fatalf("surface radii span [%v, %v], want within [%v, %v]", lo, hi, o.Radius, top)
	}
	if hi-lo < 0.5*o.MaxElevation {
		t.Fatalf("surface radii span only [%v, %v] of a %v m relief", lo, hi, o.MaxElevation)
	}
}

// TestOceanCoverage measures the sea's share of the surface on an equal-area grid independent of the one the sea level was fixed on.
func TestOceanCoverage(t *testing.T) {
	for _, ratio := range []float64{0.3, 0.6, 0.85} {
		o := smallOptions()
		o.Level = 0
		o.Ocean = ratio
		res := build(t, o)
		f := res.Field
		under, total := 0.0, 0.0
		const rows, cols = 120, 240
		for r := range rows {
			lat := (0.5 - (float64(r)+0.37)/rows) * math.Pi
			for c := range cols {
				lon := (float64(c)+0.61)/cols*2*math.Pi - math.Pi
				d := [3]float64{math.Cos(lat) * math.Cos(lon), math.Sin(lat), math.Cos(lat) * math.Sin(lon)}
				w := math.Cos(lat)
				total += w
				if f.Height01(d) < f.SeaLevel01() {
					under += w
				}
			}
		}
		got := under / total
		if math.Abs(got-ratio) > 0.02 {
			t.Errorf("ocean %v: %v of the surface is under the sea", ratio, got)
		}
		if math.Abs(res.Manifest.OceanCoverage-ratio) > 0.03 {
			t.Errorf("ocean %v: manifest oceanCoverage = %v", ratio, res.Manifest.OceanCoverage)
		}
		if res.Ocean == nil || math.Abs(res.Manifest.SeaRadius-(o.Radius+o.SeaLevel*o.MaxElevation)) > 1e-6 {
			t.Errorf("ocean %v: shell %v at radius %v", ratio, res.Ocean != nil, res.Manifest.SeaRadius)
		}
	}
	o := smallOptions()
	o.Level = 0
	o.Ocean = 0
	res := build(t, o)
	if res.Ocean != nil || res.Manifest.OceanCoverage != 0 {
		t.Fatalf("-ocean 0 left an ocean: shell %v, coverage %v", res.Ocean != nil, res.Manifest.OceanCoverage)
	}
}

// TestBiomeRulesSelectByLatitudeAndElevation holds the default layers to their places.
func TestBiomeRulesSelectByLatitudeAndElevation(t *testing.T) {
	rules := DefaultRules(0.4)
	for _, tc := range []struct {
		want                string
		h, slope, conc, lat float64
	}{
		{"seabed", 0.2, 0.05, 0, 0.5},
		{"sand", 0.415, 0.05, 0, 0.5},
		{"grass", 0.5, 0.05, 0, 0.5},
		{"desert", 0.5, 0.05, 0, 0.1},
		{"rock", 0.55, 0.6, 0, 0.5},
		{"snow", 0.9, 0.1, 0, 0.5},
		{"ice", 0.5, 0.05, 0, 0.95},
	} {
		w := biomeWeights(rules, surfaceSample{h01: tc.h, slope: tc.slope, concavity: tc.conc, latitude: tc.lat})
		best := 0
		for i := range w {
			if w[i] > w[best] {
				best = i
			}
		}
		if rules[best].Name != tc.want {
			t.Errorf("altitude %v, slope %v, latitude %v: strongest layer %s, want %s (weights %v)", tc.h, tc.slope, tc.lat, rules[best].Name, tc.want, w)
		}
	}

	o := smallOptions()
	o.Rules = ",,,,,,,tundra=0.45-0.9:0-0.4:0:3:latitude>0.6"
	got, err := o.rules()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 || got[7].Name != "tundra" {
		t.Fatalf("rules = %+v, want the defaults plus tundra", got)
	}
	w := biomeWeights(got, surfaceSample{h01: 0.6, slope: 0.1, latitude: 0.7})
	if w[7] < 0.5 {
		t.Fatalf("tundra weight at latitude 0.7 = %v, want it to dominate (%v)", w[7], w)
	}
	o.Rules = "silt=0-0.5:0-0.3:flow>0.2"
	if err := o.Validate(); err == nil || !strings.Contains(err.Error(), "latitude") {
		t.Fatalf("a rule testing flow: err = %v, want one saying only latitude is available", err)
	}
}

// TestSpherifiedCubeKeepsCellAreasEven compares the largest and smallest cell of a face under the spherified cube mapping with plain normalization.
func TestSpherifiedCubeKeepsCellAreasEven(t *testing.T) {
	const n = 64
	ratio := func(dir func(i, j int) [3]float64) float64 {
		lo, hi := math.Inf(1), math.Inf(-1)
		for j := range n {
			for i := range n {
				a, b, c, d := dir(i, j), dir(i+1, j), dir(i+1, j+1), dir(i, j+1)
				area := 0.5*length(cross(sub(b, a), sub(c, a))) + 0.5*length(cross(sub(c, a), sub(d, a)))
				lo, hi = math.Min(lo, area), math.Max(hi, area)
			}
		}
		return hi / lo
	}
	spherified := ratio(func(i, j int) [3]float64 { return faceDir(FacePZ, i, j, n) })
	normalized := ratio(func(i, j int) [3]float64 {
		return unit(cubePoint(FacePZ, float64(2*i-n)/n, float64(2*j-n)/n))
	})
	t.Logf("cell area ratio: spherified %.3f, normalized %.3f", spherified, normalized)
	if spherified > 1.6 || spherified >= normalized {
		t.Fatalf("spherified cube cell area ratio %.3f (normalized %.3f)", spherified, normalized)
	}
}

// TestDeterministicBytes builds and writes the same planet twice and compares every file.
func TestDeterministicBytes(t *testing.T) {
	o := smallOptions()
	o.Level = 0
	o.Atmosphere = &Atmosphere{Preset: "noon", SunElevation: 70, SunAzimuth: 135, SunIntensity: 1, SunDisc: true, AirDensity: 1, DustDensity: 0.8, OzoneDensity: 1}
	dirs := []string{t.TempDir(), t.TempDir()}
	for _, d := range dirs {
		if err := Write(d, build(t, o)); err != nil {
			t.Fatal(err)
		}
	}
	files := 0
	err := filepath.WalkDir(dirs[0], func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dirs[0], p)
		a, _ := os.ReadFile(p)
		b, err := os.ReadFile(filepath.Join(dirs[1], rel))
		if err != nil {
			return err
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between identical builds", rel)
		}
		files++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// 6 tiles x (3 LODs + 2 splatmaps), ocean, preview, preview map, manifest and scene.
	if files != 6*5+5 {
		t.Fatalf("wrote %d files, want %d", files, 6*5+5)
	}
}

func TestValidateRejects(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Options)
		want string
	}{
		{"tile-res", func(o *Options) { o.TileRes = 12 }, "-tile-res"},
		{"face cells", func(o *Options) { o.Level = 4; o.TileRes = 64 }, "cells along a face edge"},
		{"lods", func(o *Options) { o.TileRes = 4; o.LODs = 3 }, "-lods"},
		{"ocean", func(o *Options) { o.Ocean = 1 }, "-ocean"},
		{"sea level", func(o *Options) { o.SeaLevel = 0 }, "-sea-level"},
		{"elevation", func(o *Options) { o.MaxElevation = o.Radius }, "-max-elevation"},
		{"skirt", func(o *Options) { o.Skirt = -1 }, "-skirt"},
	} {
		o := DefaultOptions()
		tc.edit(&o)
		if err := o.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one naming %s", tc.name, err, tc.want)
		}
	}
}
