package pointcache

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/particles"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// addQuad appends quad a, b, c, d (counter-clockwise seen from outside) to m with face normal n, colour col and UVs over the unit square.
func addQuad(m *Mesh, a, b, c, d, n [3]float64, col [4]float64) {
	base := int32(len(m.Positions))
	m.Positions = append(m.Positions, a, b, c, d)
	m.Normals = append(m.Normals, n, n, n, n)
	m.Colors = append(m.Colors, col, col, col, col)
	m.UVs = append(m.UVs, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0}, [2]float64{0, 0})
	m.Tris = append(m.Tris, [3]int32{base, base + 1, base + 2}, [3]int32{base, base + 2, base + 3})
	m.TriMaterial = append(m.TriMaterial, 0, 0)
}

// box returns a closed box of half extents h centred on the origin, each face its own colour.
func box(h [3]float64) *Mesh {
	m := &Mesh{Materials: []Material{{BaseColor: [4]float64{1, 1, 1, 1}}}, HasColors: true, HasUVs: true}
	x, y, z := h[0], h[1], h[2]
	addQuad(m, [3]float64{-x, -y, z}, [3]float64{x, -y, z}, [3]float64{x, y, z}, [3]float64{-x, y, z}, [3]float64{0, 0, 1}, [4]float64{1, 0, 0, 1})
	addQuad(m, [3]float64{x, -y, -z}, [3]float64{-x, -y, -z}, [3]float64{-x, y, -z}, [3]float64{x, y, -z}, [3]float64{0, 0, -1}, [4]float64{0, 1, 0, 1})
	addQuad(m, [3]float64{x, -y, z}, [3]float64{x, -y, -z}, [3]float64{x, y, -z}, [3]float64{x, y, z}, [3]float64{1, 0, 0}, [4]float64{0, 0, 1, 1})
	addQuad(m, [3]float64{-x, -y, -z}, [3]float64{-x, -y, z}, [3]float64{-x, y, z}, [3]float64{-x, y, -z}, [3]float64{-1, 0, 0}, [4]float64{1, 1, 0, 1})
	addQuad(m, [3]float64{-x, y, z}, [3]float64{x, y, z}, [3]float64{x, y, -z}, [3]float64{-x, y, -z}, [3]float64{0, 1, 0}, [4]float64{0, 1, 1, 1})
	addQuad(m, [3]float64{-x, -y, -z}, [3]float64{x, -y, -z}, [3]float64{x, -y, z}, [3]float64{-x, -y, z}, [3]float64{0, -1, 0}, [4]float64{1, 0, 1, 1})
	return m
}

// sphere returns a closed UV sphere of radius r with smooth normals and white vertices.
func sphere(r float64, rings, segs int) *Mesh {
	m := &Mesh{Materials: []Material{{BaseColor: [4]float64{1, 1, 1, 1}}}}
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			n := [3]float64{math.Sin(th) * math.Cos(ph), math.Cos(th), math.Sin(th) * math.Sin(ph)}
			m.Positions = append(m.Positions, [3]float64{r * n[0], r * n[1], r * n[2]})
			m.Normals = append(m.Normals, n)
			m.Colors = append(m.Colors, [4]float64{1, 1, 1, 1})
			m.UVs = append(m.UVs, [2]float64{float64(j) / float64(segs), float64(i) / float64(rings)})
		}
	}
	row := int32(segs + 1)
	for i := range int32(rings) {
		for j := range int32(segs) {
			a, b, c, d := i*row+j, i*row+j+1, (i+1)*row+j+1, (i+1)*row+j
			for _, t := range [][3]int32{{a, b, c}, {a, c, d}} {
				if m.triArea(t) > 1e-12 {
					m.Tris = append(m.Tris, t)
					m.TriMaterial = append(m.TriMaterial, 0)
				}
			}
		}
	}
	return m
}

func sample(t *testing.T, m *Mesh, o Options) *Cloud {
	t.Helper()
	c, err := Sample(m, o)
	if err != nil {
		t.Fatalf("Sample(%+v): %v", o, err)
	}
	return c
}

func TestPointCountIsExact(t *testing.T) {
	m := box([3]float64{1, 0.5, 0.25})
	for _, o := range []Options{
		{Mode: Surface, Points: 1},
		{Mode: Surface, Points: 1000},
		{Mode: Surface, Points: 777, Uniform: true},
		{Mode: Volume, Points: 513},
		{Mode: Volume, Points: 300, Uniform: true},
		{Mode: Vertex, Points: 0},
		{Mode: Vertex, Points: 5},
	} {
		want := o.Points
		if o.Mode == Vertex && want == 0 {
			want = len(m.Positions)
		}
		c := sample(t, m, o)
		if c.Len() != want || len(c.Normals) != want || len(c.Colors) != want || len(c.UVs) != want || len(c.Albedo) != want || len(c.Tris) != want {
			t.Errorf("%+v: %d points, want %d in every attribute", o, c.Len(), want)
		}
	}
	if _, err := Sample(m, Options{Mode: Vertex, Points: len(m.Positions) + 1}); err == nil {
		t.Error("vertex mode with more points than vertices succeeded")
	}
}

// distToMesh is the distance from p to m's nearest triangle.
func distToMesh(m *Mesh, p [3]float64) float64 {
	best := math.Inf(1)
	for _, t := range m.Tris {
		q, _, _ := scenecore4.ClosestPointOnTri(p, m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]])
		best = min(best, norm(sub(p, q)))
	}
	return best
}

func f64(p [3]float32) [3]float64 { return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])} }

func TestSurfacePointsLieOnTheMesh(t *testing.T) {
	m := sphere(1.5, 12, 24)
	for _, uniform := range []bool{false, true} {
		c := sample(t, m, Options{Mode: Surface, Points: 2000, Seed: 3, Uniform: uniform})
		for i, p := range c.Positions {
			tri := m.Tris[c.Tris[i]]
			q, _, _ := scenecore4.ClosestPointOnTri(f64(p), m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]])
			if d := norm(sub(f64(p), q)); d > 1e-5 {
				t.Fatalf("uniform %t: point %d %v is %g from its triangle", uniform, i, p, d)
			}
			if n := norm(f64(c.Normals[i])); math.Abs(n-1) > 1e-5 {
				t.Fatalf("uniform %t: point %d normal has length %g", uniform, i, n)
			}
			// Smooth sphere normals point away from the centre.
			if dot(f64(c.Normals[i]), unit(f64(p))) < 0.95 {
				t.Fatalf("uniform %t: point %d normal %v does not face out from %v", uniform, i, c.Normals[i], p)
			}
		}
	}
}

func TestVolumePointsAreInside(t *testing.T) {
	h := [3]float64{1, 0.5, 0.25}
	c := sample(t, box(h), Options{Mode: Volume, Points: 3000, Seed: 9})
	var deep int
	for i, p := range c.Positions {
		for a := range 3 {
			if math.Abs(float64(p[a])) > h[a]+1e-6 {
				t.Fatalf("point %d %v lies outside the box", i, p)
			}
		}
		if math.Abs(float64(p[0])) < h[0]/2 && math.Abs(float64(p[1])) < h[1]/2 && math.Abs(float64(p[2])) < h[2]/2 {
			deep++
		}
	}
	// An eighth of the box's volume lies within half its extents.
	if share := float64(deep) / float64(c.Len()); math.Abs(share-0.125) > 0.03 {
		t.Errorf("%.3f of the points lie in the inner box, want about 0.125", share)
	}
	if v := c.Volume; math.Abs(v-8*h[0]*h[1]*h[2]) > 1e-9 {
		t.Errorf("volume %g, want %g", v, 8*h[0]*h[1]*h[2])
	}

	s := sphere(2, 16, 32)
	for _, uniform := range []bool{false, true} {
		c := sample(t, s, Options{Mode: Volume, Points: 2000, Seed: 4, Uniform: uniform})
		var sum float64
		for i, p := range c.Positions {
			r := norm(f64(p))
			if r > 2+1e-6 {
				t.Fatalf("uniform %t: point %d %v lies %g from the centre, outside the sphere", uniform, i, p, r)
			}
			sum += r
		}
		// Points spread evenly through a ball average three quarters of its radius from the centre.
		if mean := sum / float64(c.Len()); math.Abs(mean-1.5) > 0.08 {
			t.Errorf("uniform %t: mean radius %.3f, want about 1.5", uniform, mean)
		}
	}

	open := box(h)
	open.Tris, open.TriMaterial = open.Tris[:2], open.TriMaterial[:2]
	if _, err := Sample(open, Options{Mode: Volume, Points: 10}); err == nil {
		t.Error("volume sampling of a single flat quad succeeded")
	}
}

// TestSurfaceAreaWeighting holds per-triangle counts to the areas by Pearson's chi-square test.
func TestSurfaceAreaWeighting(t *testing.T) {
	m := &Mesh{Materials: []Material{{BaseColor: [4]float64{1, 1, 1, 1}}}}
	// Eight right triangles side by side, the k-th with legs 1 and k, so area k/2.
	for k := 1; k <= 8; k++ {
		x := float64(k * 10)
		base := int32(len(m.Positions))
		m.Positions = append(m.Positions, [3]float64{x, 0, 0}, [3]float64{x + 1, 0, 0}, [3]float64{x, float64(k), 0})
		for range 3 {
			m.Normals = append(m.Normals, [3]float64{0, 0, 1})
			m.Colors = append(m.Colors, [4]float64{1, 1, 1, 1})
			m.UVs = append(m.UVs, [2]float64{})
		}
		m.Tris = append(m.Tris, [3]int32{base, base + 1, base + 2})
		m.TriMaterial = append(m.TriMaterial, 0)
	}
	const n = 36000
	for _, seed := range []int64{1, 2, 3} {
		c := sample(t, m, Options{Mode: Surface, Points: n, Seed: seed})
		counts := make([]int, len(m.Tris))
		for _, ti := range c.Tris {
			counts[ti]++
		}
		total := m.Area()
		var chi2 float64
		for i, tri := range m.Tris {
			want := n * m.triArea(tri) / total
			chi2 += (float64(counts[i]) - want) * (float64(counts[i]) - want) / want
		}
		// The 0.999 quantile of chi-square with 7 degrees of freedom.
		if chi2 > 24.32 {
			t.Errorf("seed %d: chi-square %.2f over 24.32 for counts %v", seed, chi2, counts)
		}
	}
}

func TestUniformSpreadsPoints(t *testing.T) {
	m := sphere(1, 16, 32)
	minGap := func(c *Cloud) float64 {
		var sum float64
		for i, p := range c.Positions {
			best := math.Inf(1)
			for j, q := range c.Positions {
				if i != j {
					best = min(best, norm(sub(f64(p), f64(q))))
				}
			}
			sum += best
		}
		return sum / float64(c.Len())
	}
	random := minGap(sample(t, m, Options{Mode: Surface, Points: 800, Seed: 5}))
	uniform := minGap(sample(t, m, Options{Mode: Surface, Points: 800, Seed: 5, Uniform: true}))
	if uniform < 1.5*random {
		t.Errorf("uniform mean nearest-neighbour gap %.4f is not well above random %.4f", uniform, random)
	}
}

func encode(t *testing.T, c *Cloud, binaryFormat bool) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := EncodePCache(&b, c, Attrs, binaryFormat, []string{"test"}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSameSeedSameBytes(t *testing.T) {
	m := sphere(1, 8, 16)
	for _, o := range []Options{
		{Mode: Surface, Points: 500, Seed: 11},
		{Mode: Surface, Points: 500, Seed: 11, Uniform: true},
		{Mode: Volume, Points: 500, Seed: 11},
		{Mode: Volume, Points: 200, Seed: 11, Uniform: true},
		{Mode: Vertex, Points: 50, Seed: 11},
	} {
		a, b := encode(t, sample(t, m, o), true), encode(t, sample(t, m, o), true)
		if !bytes.Equal(a, b) {
			t.Errorf("%+v: two runs wrote different bytes", o)
		}
		o2 := o
		o2.Seed++
		if bytes.Equal(a, encode(t, sample(t, m, o2), true)) {
			t.Errorf("%+v: seeds %d and %d wrote the same bytes", o, o.Seed, o2.Seed)
		}
	}
}

// pcacheFile is what readPCache recovers from a .pcache.
type pcacheFile struct {
	format     string
	comments   []string
	properties []string
	rows       [][]float32
}

// readPCache is a minimal .pcache reader for float properties, following Unity's layout: header lines up to end_header, then the elements as text lines or little-endian values.
func readPCache(t *testing.T, data []byte) pcacheFile {
	t.Helper()
	r := bufio.NewReader(bytes.NewReader(data))
	var f pcacheFile
	elements := -1
	for first := true; ; first = false {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("header: %v", err)
		}
		line = strings.TrimSuffix(line, "\n")
		if first {
			if line != "pcache" {
				t.Fatalf("magic %q, want pcache", line)
			}
			continue
		}
		if line == "end_header" {
			break
		}
		word, rest, _ := strings.Cut(line, " ")
		switch word {
		case "comment":
			f.comments = append(f.comments, rest)
		case "format":
			f.format = rest
		case "elements":
			n, err := strconv.Atoi(rest)
			if err != nil {
				t.Fatalf("elements %q", rest)
			}
			elements = n
		case "property":
			typ, name, _ := strings.Cut(rest, " ")
			if typ != "float" {
				t.Fatalf("property type %q", typ)
			}
			f.properties = append(f.properties, name)
		default:
			t.Fatalf("unknown header line %q", line)
		}
	}
	if elements < 0 {
		t.Fatal("no elements line")
	}
	for range elements {
		row := make([]float32, len(f.properties))
		switch f.format {
		case "binary 1.0":
			for k := range row {
				var buf [4]byte
				if _, err := io.ReadFull(r, buf[:]); err != nil {
					t.Fatalf("body: %v", err)
				}
				row[k] = math.Float32frombits(binary.LittleEndian.Uint32(buf[:]))
			}
		case "ascii 1.0":
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatalf("body: %v", err)
			}
			fields := strings.Fields(line)
			if len(fields) != len(row) {
				t.Fatalf("line %q has %d values, want %d", line, len(fields), len(row))
			}
			for k, s := range fields {
				v, err := strconv.ParseFloat(s, 32)
				if err != nil {
					t.Fatal(err)
				}
				row[k] = float32(v)
			}
		default:
			t.Fatalf("format %q", f.format)
		}
		f.rows = append(f.rows, row)
	}
	if rest, _ := io.ReadAll(r); len(rest) != 0 {
		t.Fatalf("%d bytes after the last element", len(rest))
	}
	return f
}

func TestPCacheRoundTrip(t *testing.T) {
	c := sample(t, box([3]float64{1, 2, 3}), Options{Mode: Surface, Points: 64, Seed: 2})
	want := []string{"position.x", "position.y", "position.z", "normal.x", "normal.y", "normal.z", "color.r", "color.g", "color.b", "color.a", "uv.x", "uv.y", "albedo.r", "albedo.g", "albedo.b", "albedo.a"}
	for _, bin := range []bool{false, true} {
		f := readPCache(t, encode(t, c, bin))
		if wantFormat := map[bool]string{false: "ascii 1.0", true: "binary 1.0"}[bin]; f.format != wantFormat {
			t.Errorf("format %q, want %q", f.format, wantFormat)
		}
		if strings.Join(f.properties, " ") != strings.Join(want, " ") {
			t.Errorf("properties %v, want %v", f.properties, want)
		}
		if len(f.comments) != 1 || f.comments[0] != "test" {
			t.Errorf("comments %q", f.comments)
		}
		if len(f.rows) != c.Len() {
			t.Fatalf("%d rows, want %d", len(f.rows), c.Len())
		}
		for i, row := range f.rows {
			var got []float32
			for _, a := range Attrs {
				got = append(got, c.Values(a, i)...)
			}
			for k := range row {
				if row[k] != got[k] {
					t.Fatalf("binary %t: point %d %s = %v, want %v exactly", bin, i, want[k], row[k], got[k])
				}
			}
		}
	}
	// A subset keeps the attribute order.
	var b bytes.Buffer
	if err := EncodePCache(&b, c, []Attr{Position, UV}, false, nil); err != nil {
		t.Fatal(err)
	}
	if f := readPCache(t, b.Bytes()); strings.Join(f.properties, " ") != "position.x position.y position.z uv.x uv.y" {
		t.Errorf("subset properties %v", f.properties)
	}
}

// TestNSGoReadsPCache reads both encodings of a cache with NSGo Game's particles.ParsePointCache, as a particles3d emitter's pointCache does, and gets the points of the cache back, the same from the binary one, whose header is format binary 1.0, as from the ascii one.
func TestNSGoReadsPCache(t *testing.T) {
	c := sample(t, box([3]float64{1, 2, 3}), Options{Mode: Surface, Points: 64, Seed: 2})
	data := encode(t, c, true)
	if !bytes.Contains(data, []byte("\nformat binary 1.0\n")) {
		t.Fatalf("header %q", data[:min(len(data), 80)])
	}
	bin, err := particles.ParsePointCache(data)
	if err != nil {
		t.Fatal(err)
	}
	ascii, err := particles.ParsePointCache(encode(t, c, false))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(bin, ascii) {
		t.Error("the binary cache reads differently from the ascii one")
	}
	if len(bin.Positions) != c.Len() || len(bin.Normals) != c.Len() || len(bin.Colors) != c.Len() || len(bin.UVs) != c.Len() {
		t.Fatalf("%d positions, %d normals, %d colours, %d UVs, want %d of each", len(bin.Positions), len(bin.Normals), len(bin.Colors), len(bin.UVs), c.Len())
	}
	for i, p := range bin.Positions {
		n := bin.Normals[i]
		if [3]float32{p.X, p.Y, p.Z} != c.Positions[i] || [3]float32{n.X, n.Y, n.Z} != c.Normals[i] || bin.UVs[i] != c.UVs[i] {
			t.Fatalf("point %d is %v %v %v, want %v %v %v", i, p, n, bin.UVs[i], c.Positions[i], c.Normals[i], c.UVs[i])
		}
	}
}

func TestParseAttrs(t *testing.T) {
	got, err := ParseAttrs("uv, Position,normal,uv")
	if err != nil || len(got) != 3 || got[0] != Position || got[1] != Normal || got[2] != UV {
		t.Errorf("ParseAttrs = %v, %v", got, err)
	}
	for _, bad := range []string{"normal", "position,tangent"} {
		if _, err := ParseAttrs(bad); err == nil {
			t.Errorf("ParseAttrs(%q) succeeded", bad)
		}
	}
}

func TestLayout(t *testing.T) {
	for _, tc := range []struct{ n, w, h int }{{1, 1, 1}, {2, 2, 1}, {4, 2, 2}, {5, 3, 2}, {10, 4, 3}, {4096, 64, 64}, {4097, 65, 64}} {
		if w, h := Layout(tc.n); w != tc.w || h != tc.h {
			t.Errorf("Layout(%d) = %dx%d, want %dx%d", tc.n, w, h, tc.w, tc.h)
		}
	}
}

func TestPointTexturesMatchSidecar(t *testing.T) {
	dir := t.TempDir()
	c := sample(t, box([3]float64{1, 0.5, 2}), Options{Mode: Surface, Points: 37, Seed: 8})
	for _, format := range []Format{EXR, PNG} {
		path := filepath.Join(dir, "cloud."+string(format))
		if _, err := WriteTextures(path, c, Attrs, format, Sidecar{Generator: "test", Mode: Surface, Seed: 8}); err != nil {
			t.Fatal(err)
		}
		files, sidecarPath := TexturePaths(path, Attrs)
		raw, err := os.ReadFile(sidecarPath)
		if err != nil {
			t.Fatal(err)
		}
		var sc Sidecar
		if err := json.Unmarshal(raw, &sc); err != nil {
			t.Fatal(err)
		}
		if sc.Count != 37 || sc.Width != 7 || sc.Height != 6 || sc.Order != PointOrder || sc.Bounds.Min != c.Min || sc.Bounds.Max != c.Max || len(sc.Textures) != len(Attrs) {
			t.Fatalf("%s sidecar %+v", format, sc)
		}
		for ti, tex := range sc.Textures {
			if tex.Attribute != Attrs[ti] || tex.File != filepath.Base(files[tex.Attribute]) {
				t.Fatalf("%s texture %d is %s in %s", format, ti, tex.Attribute, tex.File)
			}
			texels := readTexels(t, filepath.Join(dir, tex.File), format)
			if len(texels) != sc.Width*sc.Height {
				t.Fatalf("%s: %d texels, want %d", tex.File, len(texels), sc.Width*sc.Height)
			}
			tol := float32(0)
			if format == PNG {
				tol = 1e-4 * 4
			}
			for i, texel := range texels {
				if i >= sc.Count {
					if texel != [4]float32{} {
						t.Fatalf("%s padding pixel %d = %v", tex.File, i, texel)
					}
					continue
				}
				want := c.texel(tex.Attribute, i)
				for k := range 4 {
					got := texel[k]*tex.Scale[k] + tex.Offset[k]
					if d := math.Abs(float64(got - want[k])); d > float64(tol)*max(1, math.Abs(float64(tex.Scale[k]))) {
						t.Fatalf("%s point %d channel %d decodes to %v, want %v", tex.File, i, k, got, want[k])
					}
				}
			}
		}
	}
}

func readTexels(t *testing.T, path string, format Format) [][4]float32 {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if format == EXR {
		w, h, ch, err := mediaexr.DecodeMultiLayerEXR(f)
		if err != nil {
			t.Fatal(err)
		}
		out := make([][4]float32, w*h)
		for i := range out {
			out[i] = [4]float32{ch["R"][i], ch["G"][i], ch["B"][i], ch["A"][i]}
		}
		return out
	}
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n, ok := img.(*image.NRGBA64)
	if !ok {
		t.Fatalf("%s decodes as %T, want 16-bit NRGBA", path, img)
	}
	b := n.Bounds()
	out := make([][4]float32, 0, b.Dx()*b.Dy())
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := n.NRGBA64At(x, y)
			out = append(out, [4]float32{float32(c.R) / 0xffff, float32(c.G) / 0xffff, float32(c.B) / 0xffff, float32(c.A) / 0xffff})
		}
	}
	return out
}

// TestFromBuilt reads vertex colours, UVs, the base colour texture and a mirroring transform from a built model.
func TestFromBuilt(t *testing.T) {
	// A 2x2 sRGB texture of one grey, so the bilinear sample is that grey anywhere.
	tex := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := range 4 {
		tex.SetNRGBA(i%2, i/2, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	node.SetParent(root, false)
	tr := math3d.TransformIdentity()
	tr.Scale = math3d.Vec3{X: -2, Y: 1, Z: 1}
	node.SetLocal(tr)
	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		},
		VertexColors: []math3d.Vec4{{X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 0, Y: 0, Z: 1, W: 1}, {X: 0, Y: 0, Z: 1, W: 1}},
		Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 1, Z: 1, W: 1}, BaseColorTexture: &scenemodel.Texture{Image: tex}},
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "quad", Parts: []scenemodel.Part{part}}},
	}
	m, err := FromBuilt(b)
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasColors || !m.HasUVs || !m.HasTexture || len(m.Tris) != 2 {
		t.Fatalf("mesh %+v", m)
	}
	if a := m.Area(); math.Abs(a-2) > 1e-6 {
		t.Errorf("area %g, want 2 under the x scale of -2", a)
	}
	c := sample(t, m, Options{Mode: Surface, Points: 200, Seed: 1})
	grey := SRGBToLinear(128.0 / 255)
	for i := range c.Len() {
		p, n, col, alb := c.Positions[i], c.Normals[i], c.Colors[i], c.Albedo[i]
		if p[0] > 1e-6 || p[0] < -2-1e-6 || math.Abs(float64(p[2])) > 1e-6 {
			t.Fatalf("point %v is off the mirrored quad", p)
		}
		if math.Abs(float64(n[2])-1) > 1e-5 {
			t.Fatalf("normal %v, want +z", n)
		}
		// The colour runs from red at y 0 to blue at y 1, and the uv's v from 1 to 0.
		if y := float64(p[1]); math.Abs(float64(col[0])-(1-y)) > 1e-5 || math.Abs(float64(col[2])-y) > 1e-5 || math.Abs(float64(c.UVs[i][1])-(1-y)) > 1e-5 {
			t.Fatalf("point %v colour %v uv %v", p, col, c.UVs[i])
		}
		if math.Abs(float64(alb[0])-0.5*grey) > 1e-5 || math.Abs(float64(alb[1])-grey) > 1e-5 || alb[3] != 1 {
			t.Fatalf("albedo %v, want %v", alb, [4]float64{0.5 * grey, grey, grey, 1})
		}
	}
	// The face turned back by the mirror still looks along its normal.
	if fn := unit(m.faceCross(m.Tris[0])); fn[2] < 0.99 {
		t.Errorf("mirrored face normal %v, want +z", fn)
	}
}

func TestPreview(t *testing.T) {
	m := box([3]float64{1, 0.5, 0.5})
	img := Preview(m, sample(t, m, Options{Mode: Surface, Points: 500, Seed: 1}))
	if b := img.Bounds(); b.Dx() != 2*previewPanel || b.Dy() != previewPanel {
		t.Fatalf("preview is %v", b)
	}
	lit := func(x0 int) int {
		n := 0
		for y := range previewPanel {
			for x := x0; x < x0+previewPanel; x++ {
				if img.NRGBAAt(x, y).R > 70 || img.NRGBAAt(x, y).G > 70 || img.NRGBAAt(x, y).B > 70 {
					n++
				}
			}
		}
		return n
	}
	if l, r := lit(0), lit(previewPanel); l < 20000 || r < 2000 || r >= l {
		t.Errorf("mesh panel lights %d pixels and points panel %d", l, r)
	}
}
