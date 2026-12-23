package blendgeo

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"math/cmplx"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// unwrapLimits bounds how far each island UV Unwrap lays out may differ in shape from Blender's: the largest difference of a face corner's angle in degrees, the largest relative difference of a face's share of its island's area, and the root mean square distance from the closest orientation-preserving similarity of Blender's island, relative to the island's size.
type unwrapLimits struct{ angle, area, fit float64 }

// TestUVUnwrap holds UV Unwrap to Blender island by island up to similarity, since the islands' placement is the packer's: islands are found where Blender's UVs join faces, each must keep Blender's orientation, and its corner angles, face area shares and fit to Blender's shape stay within the case's limits. Blender's islands without a boundary and unselected faces must be at (0, 0, 0) as Blender has them.
func TestUVUnwrap(t *testing.T) {
	const name = "mesh/uvunwrap_b52"
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var want geomGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{FileName: filepath.Base(name) + ".blend"})
	if err != nil {
		t.Fatal(err)
	}
	// Angle Based islands come within 0.25° of Blender's. Blender's Conformal layouts are not an exact LSCM of the same triangles (an exact LSCM computed through bpy differs from its layout of a bent grid by 0.27%), so they are held more loosely; it fills holes in a way of its own, and lays a tube out without Fill Holes in a shape of its own, so that is only held to keeping its corners in the unit square.
	limits := func(object string) unwrapLimits {
		switch {
		case strings.HasPrefix(object, "UnwrapTubeNoFill"):
			return unwrapLimits{math.Inf(1), math.Inf(1), math.Inf(1)}
		case strings.HasPrefix(object, "UnwrapTubeFill"):
			return unwrapLimits{10, 0.04, 0.002}
		case strings.Contains(object, "Conformal"):
			return unwrapLimits{2.5, 0.04, 0.002}
		}
		return unwrapLimits{0.5, 0.01, 0.001}
	}
	objects := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		objects[o.Name] = o
	}
	names := make([]string, 0, len(want.Objects))
	for n := range want.Objects {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, on := range names {
		t.Run(on, func(t *testing.T) {
			o := objects[on]
			if o == nil || o.Mesh == nil {
				t.Fatalf("the file has no mesh object %s", on)
			}
			var g *gn.Geometry
			for _, md := range o.Modifiers {
				if md.Kind == "nodes" {
					var err error
					if g, err = gn.EvalModifierGeometry(env, o, o.Mesh, md); err != nil {
						t.Fatal(err)
					}
				}
			}
			if g == nil || g.Mesh == nil {
				t.Fatal("no mesh")
			}
			m := g.Mesh
			a := m.Get("uv")
			if a == nil {
				t.Fatal("no uv attribute")
			}
			b64, err := base64.StdEncoding.DecodeString(want.Objects[on].Mesh.Attributes["uv"].Data)
			if err != nil {
				t.Fatal(err)
			}
			n := len(m.CornerVerts)
			if len(b64) != 12*n || len(a.Data.F) != 3*n {
				t.Fatalf("%d corners, Blender %d", len(a.Data.F)/3, len(b64)/12)
			}
			got, bl := make([]complex128, n), make([]complex128, n)
			for k := range n {
				f := func(i int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b64[4*i:]))) }
				bl[k] = complex(f(3*k), f(3*k+1))
				got[k] = complex(float64(a.Data.F[3*k]), float64(a.Data.F[3*k+1]))
				if a.Data.F[3*k+2] != 0 {
					t.Fatalf("corner %d has z %v", k, a.Data.F[3*k+2])
				}
			}
			lim := limits(on)
			islands := uvIslandsOf(m, bl)
			for i, cs := range islands {
				zero := true
				for _, k := range cs {
					zero = zero && bl[k] == 0
				}
				if zero {
					for _, k := range cs {
						if got[k] != 0 {
							t.Errorf("island %d: corner %d at %v, Blender (0, 0)", i, k, got[k])
							break
						}
					}
					continue
				}
				angle, area, fit, flipped := islandShapeDiff(m, cs, got, bl)
				t.Logf("island %d (%d corners): angle %.3g°, area share %.3g, fit %.3g", i, len(cs), angle, area, fit)
				for _, k := range cs {
					if got[k] == 0 || real(got[k]) < -1e-6 || imag(got[k]) < -1e-6 || real(got[k]) > 1+1e-6 || imag(got[k]) > 1+1e-6 {
						t.Errorf("island %d: corner %d at %v, outside the unit square or at (0, 0)", i, k, got[k])
						break
					}
				}
				if flipped && !math.IsInf(lim.fit, 1) {
					t.Errorf("island %d is mirrored", i)
				}
				if angle > lim.angle || area > lim.area || fit > lim.fit {
					t.Errorf("island %d: angle %.3g° (limit %g), area share %.3g (limit %g), fit %.3g (limit %g)", i, angle, lim.angle, area, lim.area, fit, lim.fit)
				}
			}
		})
	}
}

// uvIslandsOf groups the corners of m's faces by the islands uv makes of them: faces sharing an edge are in one island when uv gives both ends of the edge the same value on both faces.
func uvIslandsOf(m *gn.Mesh, uv []complex128) [][]int32 {
	nf := m.Faces()
	parent := make([]int, nf)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	face := make([]int, len(m.CornerVerts))
	next := make([]int32, len(m.CornerVerts))
	for f := range nf {
		a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
		for k := a; k < b; k++ {
			face[k] = f
			next[k] = k + 1
			if k+1 == b {
				next[k] = a
			}
		}
	}
	type side struct{ a, b int32 }
	edges := map[[2]int32][]side{}
	for k := range m.CornerVerts {
		v0, v1 := m.CornerVerts[k], m.CornerVerts[next[k]]
		e := [2]int32{min(v0, v1), max(v0, v1)}
		edges[e] = append(edges[e], side{int32(k), next[k]})
	}
	for _, ss := range edges {
		if len(ss) != 2 {
			continue
		}
		p, q := ss[0], ss[1]
		if m.CornerVerts[p.a] != m.CornerVerts[q.a] {
			q.a, q.b = q.b, q.a
		}
		if uv[p.a] == uv[q.a] && uv[p.b] == uv[q.b] {
			parent[find(face[p.a])] = find(face[q.a])
		}
	}
	byRoot := map[int]int{}
	var out [][]int32
	for f := range nf {
		r := find(f)
		i, ok := byRoot[r]
		if !ok {
			i = len(out)
			byRoot[r] = i
			out = append(out, nil)
		}
		for k := m.FaceOffsets[f]; k < m.FaceOffsets[f+1]; k++ {
			out[i] = append(out[i], k)
		}
	}
	return out
}

// islandShapeDiff compares the island of corners cs laid out by got and by Blender: the largest difference of a face corner's angle in degrees, the largest relative difference of a face's share of the island's UV area, the root mean square distance of got from the closest orientation-preserving similarity of Blender's corners relative to the square root of Blender's island area, and whether got is mirrored.
func islandShapeDiff(m *gn.Mesh, cs []int32, got, want []complex128) (angle, area, fit float64, flipped bool) {
	faces := map[int]bool{}
	var order []int
	for _, k := range cs {
		f := faceOfCorner(m, k)
		if !faces[f] {
			faces[f] = true
			order = append(order, f)
		}
	}
	faceArea := func(uv []complex128, f int) float64 {
		a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
		s := 0.0
		for k := a; k < b; k++ {
			n := k + 1
			if n == b {
				n = a
			}
			s += real(uv[k])*imag(uv[n]) - imag(uv[k])*real(uv[n])
		}
		return s / 2
	}
	var totG, totW float64
	for _, f := range order {
		totG += faceArea(got, f)
		totW += faceArea(want, f)
	}
	flipped = (totG < 0) != (totW < 0)
	for _, f := range order {
		area = max(area, math.Abs(faceArea(got, f)/totG-faceArea(want, f)/totW)/math.Abs(faceArea(want, f)/totW))
		a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
		for k := a; k < b; k++ {
			p, n := k-1, k+1
			if k == a {
				p = b - 1
			}
			if n == b {
				n = a
			}
			ang := func(uv []complex128) float64 { return math.Abs(cmplx.Phase((uv[n] - uv[k]) / (uv[p] - uv[k]))) }
			angle = max(angle, math.Abs(ang(got)-ang(want))*180/math.Pi)
		}
	}
	// Least squares w = s z + t over the corners, z the kiln UVs and w Blender's.
	var mz, mw complex128
	for _, k := range cs {
		mz += got[k]
		mw += want[k]
	}
	mz /= complex(float64(len(cs)), 0)
	mw /= complex(float64(len(cs)), 0)
	var num complex128
	den := 0.0
	for _, k := range cs {
		z, w := got[k]-mz, want[k]-mw
		num += cmplx.Conj(z) * w
		den += real(z)*real(z) + imag(z)*imag(z)
	}
	s := num / complex(den, 0)
	sq := 0.0
	for _, k := range cs {
		d := cmplx.Abs(s*(got[k]-mz) - (want[k] - mw))
		sq += d * d
	}
	fit = math.Sqrt(sq/float64(len(cs))) / math.Sqrt(math.Abs(totW))
	return angle, area, fit, flipped
}

func faceOfCorner(m *gn.Mesh, k int32) int {
	f, _ := slices.BinarySearch(m.FaceOffsets, k+1)
	return f - 1
}
