package sceneuvminimize

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvfollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// makeCurvedRoadMesh is a road of rows x cols quads curving around the Y axis and climbing as it goes, its columns of uneven angular width, each quad split into triangles (b0, b1, t1) and (b0, t1, t0).
func makeCurvedRoadMesh(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	angle := 0.0
	angles := []float64{0}
	for c := range cols {
		angle += 0.12 * (1 + 0.5*math.Sin(float64(2*c+1)))
		angles = append(angles, angle)
	}
	for r := 0; r <= rows; r++ {
		radius := 2 + 0.4*float64(r)
		for _, a := range angles {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(radius * math.Cos(a)), Y: float32(0.3 * a), Z: float32(radius * math.Sin(a))})
		}
	}
	stride := uint32(cols + 1)
	for r := range rows {
		for c := range cols {
			b0 := uint32(r)*stride + uint32(c)
			b1, t0 := b0+1, b0+stride
			t1 := t0 + 1
			m.Indices = append(m.Indices, b0, b1, t1, b0, t1, t0)
		}
	}
	return m
}

// stripPairer joins triangles 2i and 2i+1, laid out as (a, b, c) and (a, c, d), into the quad (a, b, c, d).
func stripPairer(_ []math3d.Vec3, tris [][3]uint32) []sceneuvfollow.UVQuad {
	var out []sceneuvfollow.UVQuad
	for i := 0; i+1 < len(tris); i += 2 {
		a, b, c := tris[i][0], tris[i][1], tris[i][2]
		out = append(out, sceneuvfollow.UVQuad{T0: i, T1: i + 1, Verts: [4]int{int(a), int(b), int(c), int(tris[i+1][2])}})
	}
	return out
}

func TestFollowQuadsCurvedRoadGrid(t *testing.T) {
	const cols, rows = 7, 2
	m := makeCurvedRoadMesh(cols, rows)
	pos := func(i uint32) [3]float64 {
		p := m.Positions[i]
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	dist := func(a, b uint32) float64 { return scenesculpt.Norm3(scenecore3.Sub3(pos(a), pos(b))) }
	stride := uint32(cols + 1)
	for _, mode := range []sceneuvfollow.UVEdgeLengthMode{sceneuvfollow.UVEdgeLengthEven, sceneuvfollow.UVEdgeLengthLength, sceneuvfollow.UVEdgeLengthAverage} {
		t.Run(string(mode), func(t *testing.T) {
			uv, charts, regions, quads := sceneuvabf.FollowQuadsProjectCharts(m, math3d.Mat4Identity(), mode, sceneuvproject.DefaultSmartAngleLimit, sceneuvlscm.UVSeamAuto, stripPairer)
			if quads != cols*rows || regions != 1 {
				t.Fatalf("quads %d in %d regions, want %d in 1", quads, regions, cols*rows)
			}
			for _, c := range charts {
				if c != 0 {
					t.Fatalf("chart ids %v, want all 0", charts)
				}
			}
			var widths [rows][cols]float64
			for q := range cols * rows {
				t0, t1 := 3*(2*q), 3*(2*q+1)
				b0, b1, t1v, t0v := uv[t0], uv[t0+1], uv[t0+2], uv[t1+2]
				for _, e := range [][2][2]float64{{b0, b1}, {b1, t1v}, {t1v, t0v}, {t0v, b0}} {
					if e[0][0] != e[1][0] && e[0][1] != e[1][1] {
						t.Fatalf("quad %d edge %v -> %v is not axis-aligned", q, e[0], e[1])
					}
				}
				if uvSignedArea(b0, b1, t1v) <= 0 {
					t.Fatalf("quad %d is flipped", q)
				}
				widths[q/cols][q%cols] = math.Hypot(b1[0]-b0[0], b1[1]-b0[1])
			}
			for c := range cols {
				for r := range rows {
					var want float64
					switch mode {
					case sceneuvfollow.UVEdgeLengthEven:
						want = widths[0][0]
					case sceneuvfollow.UVEdgeLengthLength:
						// Rows above the seed's are reached across their bottom edge and keep the width of the row below.
						want = 0.5 * (dist(uint32(c), uint32(c)+1) + dist(stride+uint32(c), stride+uint32(c)+1))
					default:
						for rr := 0; rr <= rows; rr++ {
							v := uint32(rr)*stride + uint32(c)
							want += dist(v, v+1)
						}
						want /= rows + 1
					}
					if math.Abs(widths[r][c]-want) > 1e-9*max(1, want) {
						t.Errorf("row %d column %d width %.9f, want %.9f", r, c, widths[r][c], want)
					}
				}
			}
			if mode == sceneuvfollow.UVEdgeLengthAverage {
				// An unbroken grid: every vertex has one UV in every quad around it.
				seen := map[uint32][2]float64{}
				for corner, v := range m.Indices {
					if o, ok := seen[v]; ok && o != uv[corner] {
						t.Fatalf("vertex %d torn: %v and %v", v, o, uv[corner])
					}
					seen[v] = uv[corner]
				}
			}
		})
	}
}

func TestFollowQuadsProjectPacksGridsAxisAligned(t *testing.T) {
	m := makeCurvedRoadMesh(6, 1)
	// A cap triangle off the end of the road falls back to LSCM.
	n := uint32(len(m.Positions))
	m.Positions = append(m.Positions, math3d.Vec3{X: 2.2, Y: -0.1, Z: -0.4})
	m.Indices = append(m.Indices, 7, 0, n)
	b := makeBuiltSingle("road", m)
	rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectFollowQuads, EdgeLength: sceneuvfollow.UVEdgeLengthLength, PairQuads: stripPairer, PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Quads != 6 || rep.Charts != 2 {
		t.Fatalf("report %+v, want 6 quads in 2 charts", rep)
	}
	out := b.Drawables[0].Parts[0].Mesh
	assertUVsInUnitSquare(t, out)
	for q := range 6 {
		c := out.Indices[6*q : 6*q+6]
		for _, e := range [][2]uint32{{c[0], c[1]}, {c[1], c[2]}, {c[2], c[5]}, {c[5], c[0]}} {
			a, b := out.UVs[e[0]], out.UVs[e[1]]
			if a.X != b.X && a.Y != b.Y {
				t.Fatalf("packed quad %d edge %v -> %v is not axis-aligned", q, a, b)
			}
		}
	}

	if _, err := sceneuvabf.ProjectBuiltUVs(makeBuiltSingle("road", makeCurvedRoadMesh(2, 1)), "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectFollowQuads}); err == nil {
		t.Error("follow-quads without a pairer: want an error")
	}
	if _, err := sceneuvabf.ProjectBuiltUVs(makeBuiltSingle("road", makeCurvedRoadMesh(2, 1)), "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectFollowQuads, PairQuads: stripPairer, EdgeLength: "bogus"}); err == nil {
		t.Error("bogus edge length mode: want an error")
	}
}
