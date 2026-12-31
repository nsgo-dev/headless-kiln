package clitests8

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cligen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
)

const (
	// facingGrid is how many samples the longer side of a view of a model has.
	facingGrid = 72
)

// facingViews are the directions, as azimuth and elevation in degrees, a model is looked at from: all around it, from a standing viewer's height and from above.
var facingViews = func() (views [][2]float64) {
	for az := 20.0; az < 360; az += 60 {
		views = append(views, [2]float64{az, 12}, [2]float64{az + 30, 45})
	}
	return views
}()

// facingTriangle is a triangle in world space, counter-clockwise seen from its front.
type facingTriangle struct {
	p        [3]math3d.Vec3
	normal   math3d.Vec3 // mean of the vertex normals, zero when the mesh has none
	material int
	part     int  // node and primitive the triangle is of
	mirrored bool // whether it shows its texture mirrored
}

// facingMaterial is what of a material decides which faces are seen.
type facingMaterial struct {
	name                 string
	doubleSided, blended bool
	masked               bool // its image has holes
	color                [3]float32
}

// facingModel is a generated model as a list of triangles.
type facingModel struct {
	tris      []facingTriangle
	materials []facingMaterial
	parts     []string
	min, max  math3d.Vec3
	warnings  []string // of kiln check
	mirrored  int      // triangles that show a texture mirrored
}

// loadFacingModel reads the drawn triangles of a .glb file.
func loadFacingModel(path string) (*facingModel, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := gltf.LoadWithOptions(b, nil, gltf.LoadOptions{MaxDecodedBytes: 1 << 30})
	if err != nil {
		return nil, err
	}
	m := &facingModel{min: math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}}
	m.max = m.min.Scale(-1)
	for _, mat := range doc.Materials {
		c := mat.BaseColorFactor
		m.materials = append(m.materials, facingMaterial{name: mat.Name, doubleSided: mat.DoubleSided, blended: mat.AlphaMode == gltf.AlphaBlend || mat.Transmission != nil, masked: mat.AlphaMode == gltf.AlphaMask, color: [3]float32{c.X, c.Y, c.Z}})
	}
	m.materials = append(m.materials, facingMaterial{name: "no material", color: [3]float32{0.8, 0.8, 0.8}})
	for _, ni := range doc.DrawableNodes() {
		n := &doc.Nodes[ni]
		world := n.WorldMatrix
		if n.Skin >= 0 {
			world = math3d.Mat4Identity() // a skinned mesh in its bind pose stands in model space
		}
		mirrored := world.Det() < 0
		for pi := range doc.Meshes[n.Mesh].Primitives {
			p := &doc.Meshes[n.Mesh].Primitives[pi]
			if p.Mode != gltf.ModeTriangles {
				continue
			}
			mat := p.Material
			if mat < 0 || mat >= len(doc.Materials) {
				mat = len(doc.Materials)
			}
			at := func(i int) (math3d.Vec3, math3d.Vec3) {
				v := world.TransformPoint(p.Positions[i])
				if len(p.Normals) == 0 {
					return v, math3d.Vec3{}
				}
				tip := world.TransformPoint(p.Positions[i].Add(p.Normals[i]))
				return v, tip.Sub(v)
			}
			count := len(p.Indices)
			index := func(i int) int { return int(p.Indices[i]) }
			if count == 0 {
				count, index = len(p.Positions), func(i int) int { return i }
			}
			for i := 0; i+2 < count; i += 3 {
				t := facingTriangle{material: mat, part: len(m.parts)}
				for k := range 3 {
					v, normal := at(index(i + k))
					t.p[k], t.normal = v, t.normal.Add(normal)
					m.min, m.max = m.min.Min(v), m.max.Max(v)
				}
				if mirrored {
					t.p[1], t.p[2] = t.p[2], t.p[1]
				}
				if len(p.TexCoords0) > 0 {
					// V points down the image, so an unmirrored counter-clockwise triangle has a negative UV area. Below a millionth of the image rounding decides the sign.
					a, b, c := p.TexCoords0[index(i)], p.TexCoords0[index(i+1)], p.TexCoords0[index(i+2)]
					area := (float64(b.X-a.X)*float64(c.Y-a.Y) - float64(c.X-a.X)*float64(b.Y-a.Y)) / 2
					if mirrored {
						area = -area
					}
					if area > 1e-6 {
						m.mirrored++
						t.mirrored = true
					}
				}
				m.tris = append(m.tris, t)
			}
			m.parts = append(m.parts, n.Name)
		}
	}
	if len(m.tris) == 0 {
		return nil, fmt.Errorf("no triangles")
	}
	return m, nil
}

// dropCards leaves out the triangles of leaves, grass and the like that have another for their back. Both show the same side of the image and share the normals of the volume they stand for, as ownBacks and mirroredOnPurpose say of trees.
func (m *facingModel) dropCards() {
	type corners [3]math3d.Vec3
	// key starts at the corner that comes first, so that it does not depend on where the triangle starts.
	key := func(p corners, back bool) corners {
		if back {
			p[1], p[2] = p[2], p[1]
		}
		first := 0
		for i := 1; i < 3; i++ {
			a, b := p[i], p[first]
			if cmp.Or(cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z)) < 0 {
				first = i
			}
		}
		return corners{p[first], p[(first+1)%3], p[(first+2)%3]}
	}
	fronts := map[corners]bool{}
	for _, t := range m.tris {
		if m.materials[t.material].masked {
			fronts[key(t.p, false)] = true
		}
	}
	m.tris = slices.DeleteFunc(m.tris, func(t facingTriangle) bool {
		if !m.materials[t.material].masked || !fronts[key(t.p, true)] {
			return false
		}
		if t.mirrored {
			m.mirrored--
		}
		return true
	})
}

// facingImage is what one view of a model shows: for each sample the front face and the back face nearest to the viewer, -1 for none.
type facingImage struct {
	w, h        int
	front, back []int32
	frontZ      []float32 // depth of front, growing towards the viewer
	backZ       []float32
}

// view looks at the model from azimuth and elevation, in parallel projection, at the triangles that keep reports true for.
func (m *facingModel) view(az, el float64, grid int, keep func(*facingTriangle) bool) *facingImage {
	sa, ca := math.Sincos(az * math.Pi / 180)
	se, ce := math.Sincos(el * math.Pi / 180)
	right := math3d.Vec3{X: float32(ca), Z: float32(-sa)}
	forward := math3d.Vec3{X: float32(sa * ce), Y: float32(se), Z: float32(ca * ce)} // towards the viewer
	up := forward.Cross(right)
	lo, hi := [2]float32{math.MaxFloat32, math.MaxFloat32}, [2]float32{-math.MaxFloat32, -math.MaxFloat32}
	for i := range 8 {
		c := m.min
		if i&1 != 0 {
			c.X = m.max.X
		}
		if i&2 != 0 {
			c.Y = m.max.Y
		}
		if i&4 != 0 {
			c.Z = m.max.Z
		}
		x, y := c.Dot(right), c.Dot(up)
		lo, hi = [2]float32{min(lo[0], x), min(lo[1], y)}, [2]float32{max(hi[0], x), max(hi[1], y)}
	}
	step := max(hi[0]-lo[0], hi[1]-lo[1]) / float32(grid)
	img := &facingImage{w: int((hi[0]-lo[0])/step) + 1, h: int((hi[1]-lo[1])/step) + 1}
	n := img.w * img.h
	img.front, img.back, img.frontZ, img.backZ = make([]int32, n), make([]int32, n), make([]float32, n), make([]float32, n)
	for i := range n {
		img.front[i], img.back[i], img.frontZ[i], img.backZ[i] = -1, -1, -math.MaxFloat32, -math.MaxFloat32
	}
	for ti := range m.tris {
		t := &m.tris[ti]
		if keep != nil && !keep(t) {
			continue
		}
		var x, y, z [3]float32
		for k, p := range t.p {
			x[k], y[k], z[k] = (p.Dot(right)-lo[0])/step, (p.Dot(up)-lo[1])/step, p.Dot(forward)
		}
		area := (x[1]-x[0])*(y[2]-y[0]) - (x[2]-x[0])*(y[1]-y[0])
		if area == 0 {
			continue
		}
		ids, depth := img.front, img.frontZ
		if area < 0 && !m.materials[t.material].doubleSided {
			ids, depth = img.back, img.backZ
		}
		x0, x1 := max(int(math.Ceil(float64(min(x[0], x[1], x[2])-0.5))), 0), min(int(math.Floor(float64(max(x[0], x[1], x[2])-0.5))), img.w-1)
		y0, y1 := max(int(math.Ceil(float64(min(y[0], y[1], y[2])-0.5))), 0), min(int(math.Floor(float64(max(y[0], y[1], y[2])-0.5))), img.h-1)
		for py := y0; py <= y1; py++ {
			for px := x0; px <= x1; px++ {
				sx, sy := float32(px)+0.5, float32(py)+0.5
				a := ((x[1]-sx)*(y[2]-sy) - (x[2]-sx)*(y[1]-sy)) / area
				b := ((x[2]-sx)*(y[0]-sy) - (x[0]-sx)*(y[2]-sy)) / area
				c := 1 - a - b
				if a < 0 || b < 0 || c < 0 {
					continue
				}
				if d, i := a*z[0]+b*z[1]+c*z[2], py*img.w+px; d > depth[i] {
					ids[i], depth[i] = int32(ti), d
				}
			}
		}
	}
	return img
}

// inward returns the back face the viewer looks at in sample i, which a renderer leaves out so that the model has a hole there, or -1. A back face on or barely in front of a front face, as of a sheet made of two, does not count.
func (img *facingImage) inward(i int, gap float32) int32 {
	if img.back[i] < 0 || img.front[i] >= 0 && img.backZ[i] < img.frontZ[i]+gap {
		return -1
	}
	return img.back[i]
}

// size is the diagonal of the model's bounds.
func (m *facingModel) size() float32 { return m.max.Sub(m.min).Len() }

// facingHoles counts, over all views, the samples of the model and for each material those in which its culled back faces are what the viewer looks at. Glass hides no hole behind it.
func (m *facingModel) facingHoles(views [][2]float64) (samples int, holes []int) {
	holes = make([]int, len(m.materials))
	gap := m.size() * 2e-3
	blended := slices.ContainsFunc(m.materials, func(f facingMaterial) bool { return f.blended })
	for _, v := range views {
		all := m.view(v[0], v[1], facingGrid, nil)
		solid := all
		if blended {
			solid = m.view(v[0], v[1], facingGrid, func(t *facingTriangle) bool { return !m.materials[t.material].blended })
		}
		for i := range all.front {
			if all.front[i] >= 0 || all.back[i] >= 0 {
				samples++
			}
			if t := solid.inward(i, gap); t >= 0 {
				holes[m.tris[t].material]++
			} else if t := all.inward(i, gap); t >= 0 && m.materials[m.tris[t].material].blended {
				holes[m.tris[t].material]++
			}
		}
	}
	return samples, holes
}

// facingAgainstNormals returns for each material its surface area and the part of it whose winding is against the vertex normals.
func (m *facingModel) facingAgainstNormals() (area, against []float64) {
	area, against = make([]float64, len(m.materials)), make([]float64, len(m.materials))
	for i := range m.tris {
		t := &m.tris[i]
		n := t.p[1].Sub(t.p[0]).Cross(t.p[2].Sub(t.p[0]))
		a := float64(n.Len()) / 2
		area[t.material] += a
		if float64(n.Dot(t.normal)) < -0.05*2*a*float64(t.normal.Len()) {
			against[t.material] += a
		}
	}
	return area, against
}

// flatTriangles counts the triangles without an area, as kiln check -no-degenerate does.
func (m *facingModel) flatTriangles() (n int) {
	for i := range m.tris {
		if p := &m.tris[i].p; !scenetopology.HasArea(p[0], p[1], p[2]) {
			n++
		}
	}
	return n
}

// reversedEdges counts, for each material, the edges two triangles share, and only those two, that both run along in the same direction, so that one of them is wound the wrong way round. Vertices at one place are one vertex, across the parts of the model, as in kiln inspect -topology, which also counts the edges more triangles meet at, where one part stands on another.
func (m *facingModel) reversedEdges() []int {
	type use struct{ up, down, material int }
	ids := map[scenecore3.QuantVert]int{}
	edges := make(map[[2]int]use, len(m.tris)*3/2)
	for i := range m.tris {
		t := &m.tris[i]
		var v [3]int
		for k, p := range t.p {
			q := scenecore5.QuantizeWorld(p)
			id, ok := ids[q]
			if !ok {
				id = len(ids)
				ids[q] = id
			}
			v[k] = id
		}
		if v[0] == v[1] || v[1] == v[2] || v[2] == v[0] {
			continue
		}
		for k := range 3 {
			a, b := v[k], v[(k+1)%3]
			u := edges[[2]int{min(a, b), max(a, b)}]
			if a < b {
				u.up++
			} else {
				u.down++
			}
			u.material = t.material
			edges[[2]int{min(a, b), max(a, b)}] = u
		}
	}
	reversed := make([]int, len(m.materials))
	for _, u := range edges {
		if u.up == 2 && u.down == 0 || u.up == 0 && u.down == 2 {
			reversed[u.material]++
		}
	}
	return reversed
}

// checkWarnings returns what kiln check warns of in a .glb file.
func checkWarnings(path string) (warnings []string, err error) {
	res, err := authorglb.Check(context.Background(), path, authorglb.CheckOptions{})
	if err != nil {
		return nil, err
	}
	for _, d := range res.Diagnostics {
		if d.Severity != diag.Info {
			warnings = append(warnings, d.Code+": "+d.Message)
		}
	}
	return warnings, nil
}

// styledMesh is a mesh generator with one value of the flag that picks what it makes.
type styledMesh struct {
	kind  string
	args  []string
	maker bool // kind is a command of its own, not one of gen mesh
	kit   bool // kind is one of gen kit
}

func (s styledMesh) String() string { return strings.Join(append([]string{s.kind}, s.args...), " ") }

// command is the command line that makes the mesh, without its output.
func (s styledMesh) command() []string {
	if s.maker {
		return append([]string{s.kind}, s.args...)
	}
	family := cligen.Mesh
	if s.kit {
		family = cligen.Kit
	}
	return append([]string{"gen", family, s.kind}, s.args...)
}

// facingArgs are the flags of the meshes that cannot be made without any.
var facingArgs = map[string][]string{
	"fence":  {"-rect", "8,6"},
	"text3d": {"-text", "Kiln 8"},
}

// styledKinds lists every generator of a family of kiln gen with every value of its -style, -type or -preset.
func styledKinds(family string) (all []styledMesh) {
	for _, g := range cligen.Catalog {
		if g.Family != family {
			continue
		}
		fs := flag.NewFlagSet("", flag.ContinueOnError)
		g.Command.Define(&cliassemble2.App{Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard}, fs)
		styled := false
		for _, name := range []string{"style", "type", "preset"} {
			if f := fs.Lookup(name); f != nil {
				for _, s := range kindStyles(strings.ReplaceAll(f.Usage, "`", "")) {
					all = append(all, styledMesh{kind: g.Kind, args: append([]string{"-" + name, s}, facingArgs[g.Kind]...), kit: family == cligen.Kit})
					styled = true
				}
			}
		}
		if !styled {
			all = append(all, styledMesh{kind: g.Kind, args: facingArgs[g.Kind], kit: family == cligen.Kit})
		}
	}
	return all
}

// styledMeshes lists every mesh generator in every style, and the sweeps that kiln curve and kiln road build with sides, ends and materials of their own.
func styledMeshes() []styledMesh {
	all := styledKinds(cligen.Mesh)
	for _, profile := range scenespline.SplineProfiles() {
		if profile != scenespline.SplineProfileCustom {
			all = append(all, styledMesh{kind: "curve", args: []string{"-profile", profile, "-points", "0,0,0;10,1,0;20,0,6;30,0,6"}, maker: true})
		}
	}
	for _, path := range authormeshrocket.MeshRoadPaths {
		all = append(all, styledMesh{kind: "road", args: []string{"-mode", "slab", "-style", path}, maker: true})
	}
	return all
}

// eachMesh runs every mesh of all and hands fn its model, on all processors at once.
func eachMesh(t *testing.T, all []styledMesh, fn func(s styledMesh, m *facingModel, err error)) {
	dir := t.TempDir()
	next := make(chan int)
	var wg sync.WaitGroup
	for w := range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for i := range next {
				out := filepath.Join(dir, fmt.Sprintf("%d", w), "m.glb")
				code, _, stderr := clitest1.RunCapture(t, append(all[i].command(), "-o", out)...)
				if code != clicore.ExitOK {
					fn(all[i], nil, fmt.Errorf("exit %d: %s", code, stderr))
					continue
				}
				m, err := loadFacingModel(out)
				if err == nil {
					m.warnings, err = checkWarnings(out)
				}
				fn(all[i], m, err)
			}
		})
	}
	for i := range all {
		next <- i
	}
	close(next)
	wg.Wait()
}

// facingRooms are the meshes that are places to stand in: their walls face the viewer inside and leave the view from outside open.
var facingRooms = map[string]bool{"cave": true, "tunnel": true, "catacombs": true, "dungeon": true}

// TestMeshFaces makes every mesh in every style, once for all its checks because that is what takes the time, and looks for
//
//   - faces that a renderer leaves out: those wound against their normals, and back faces that are the first thing a viewer sees of the model. A generator that fails has a part wound the wrong way round, which authorwinding.FaceOutward mends, or an open sheet, which needs a double-sided material or a second side;
//   - edges at which one of two faces is wound the wrong way round, which its builder has to put right: turning faces round afterwards can leave them all alike and inside out;
//   - triangles without an area, which authorwinding.FaceOutward and authorwinding.WithArea leave out;
//   - anything kiln check warns of, such as parts of different materials that z-fight in sight;
//   - faces that show a texture mirrored, beyond those of mirroredOnPurpose. A generator that fails builds its meshes without sceneuvupright.Mesh, which turns the UVs of its parts the right way round.
func TestMeshFaces(t *testing.T) {
	var mu sync.Mutex
	made := map[string]int{}
	mirrored := map[string]int{}
	eachMesh(t, styledMeshes(), func(s styledMesh, m *facingModel, err error) {
		if err != nil {
			mu.Lock()
			made[s.kind] += 0 // help texts also name things that are not styles
			mu.Unlock()
			return
		}
		area, against := m.facingAgainstNormals()
		flat := m.flatTriangles()
		reversed := m.reversedEdges()
		samples, holes := 1, make([]int, len(m.materials))
		if !facingRooms[s.kind] {
			samples, holes = m.facingHoles(facingViews)
		}
		mu.Lock()
		defer mu.Unlock()
		made[s.kind]++
		for _, w := range m.warnings {
			t.Errorf("%s: kiln check warns of it: %s", s, w)
		}
		mirrored[s.kind] += m.mirrored
		if m.mirrored > 0 && mirroredOnPurpose[s.kind] == "" {
			t.Errorf("%s: %d triangles show a texture mirrored", s, m.mirrored)
		}
		if flat > 0 {
			t.Errorf("%s: %d triangles have no area", s, flat)
		}
		for i, mat := range m.materials {
			if reversed[i] > 0 {
				t.Errorf("%s: %d edges of %s are between two triangles wound opposite ways", s, reversed[i], mat.name)
			}
			// Cards of leaves and mist are seen from both sides and borrow the normals of the volume that they stand for; a tight bend folds a few faces of a rope or hose.
			if part := against[i] / max(area[i], 1e-12); part > 0.15 && !mat.doubleSided && ownBacks[s.kind] != mat.name {
				t.Errorf("%s: %.1f%% of %s is wound against its normals", s, 100*part, mat.name)
			}
			if part := float64(holes[i]) / float64(samples); part > 0.003 {
				t.Errorf("%s: a viewer looks at back faces of %s in %.1f%% of the model", s, mat.name, 100*part)
			}
		}
	})
	for kind, n := range made {
		if n == 0 {
			t.Errorf("no style of %s could be made", kind)
		}
	}
	for kind := range mirroredOnPurpose {
		if mirrored[kind] == 0 {
			t.Errorf("mirroredOnPurpose lists %s, of which no triangle is mirrored", kind)
		}
	}
}

// mirroredOnPurpose are the meshes some faces of which show a texture mirrored, each with why that is right.
var mirroredOnPurpose = map[string]string{
	"tree":    "the back of a leaf card shows the same twig as its front, as light through the leaves would",
	"vfx":     "U is the effect's life from its tail to its leading edge and V its width from the inside out, which a scrolling shader reads, and both sides are seen",
	"weather": "the scrollUV rates it reports are along its U and V, and both sides of its sheets and cards are seen",
}

// ownBacks are the materials, by mesh, whose cards have triangles of their own for their backs, which share the normals of the front so that both sides are lit as the volume the cards stand for.
var ownBacks = map[string]string{"tree": "foliage"}

// openGround are the kits whose models are pieces of ground without an underside, which a viewer beside them sees the back faces of.
var openGround = map[string]bool{"biome": true, "planet": true}

// facingFaults lists the triangles of a kit's model that have no area, the materials wound against their normals and those whose back faces a viewer sees, as TestMeshFaces does for a mesh.
func (m *facingModel) facingFaults(name string, open bool) (faults []string) {
	if flat := m.flatTriangles(); flat > 0 {
		faults = append(faults, fmt.Sprintf("%s: %d triangles have no area", name, flat))
	}
	area, against := m.facingAgainstNormals()
	samples, holes := 1, make([]int, len(m.materials))
	if !open {
		samples, holes = m.facingHoles(facingViews)
	}
	for i, mat := range m.materials {
		if part := against[i] / max(area[i], 1e-12); part > 0.15 && !mat.doubleSided {
			faults = append(faults, fmt.Sprintf("%s: %.1f%% of %s is wound against its normals", name, 100*part, mat.name))
		}
		if part := float64(holes[i]) / float64(samples); part > 0.003 {
			faults = append(faults, fmt.Sprintf("%s: a viewer looks at back faces of %s in %.1f%% of the model", name, mat.name, 100*part))
		}
	}
	return faults
}

// TestKitsReadUnmirrored makes every kit in every style and looks in all its models for faces that show a texture mirrored for those that facingFaults lists and for anything kiln check warns of, as TestMeshFaces does in meshes. Each kit is a subtest.
func TestKitsReadUnmirrored(t *testing.T) {
	kits := map[string][]styledMesh{}
	for _, s := range styledKinds(cligen.Kit) {
		kits[s.kind] = append(kits[s.kind], s)
	}
	for kind, styles := range kits {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			dir, made := t.TempDir(), 0
			for i, s := range styles {
				out := filepath.Join(dir, strconv.Itoa(i))
				// A kit writes one model, or with -out-dir a directory of them.
				code, _, _ := clitest1.RunCapture(t, append(s.command(), "-o", filepath.Join(out, "kit.glb"))...)
				if code != clicore.ExitOK {
					code, _, _ = clitest1.RunCapture(t, append(s.command(), "-out-dir", out)...)
				}
				if code != clicore.ExitOK {
					continue // help texts also name things that are not styles
				}
				err := filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
					if err != nil || filepath.Ext(path) != ".glb" {
						return err
					}
					m, err := loadFacingModel(path)
					if err != nil {
						return err
					}
					made++
					warnings, err := checkWarnings(path)
					if err != nil {
						return err
					}
					for _, w := range warnings {
						t.Errorf("%s: %s: kiln check warns of it: %s", s, filepath.Base(path), w)
					}
					if openGround[kind] {
						m.dropCards()
					}
					if m.mirrored > 0 {
						t.Errorf("%s: %s: %d triangles show a texture mirrored", s, filepath.Base(path), m.mirrored)
					}
					for _, f := range m.facingFaults(filepath.Base(path), facingRooms[kind] || openGround[kind]) {
						t.Errorf("%s: %s", s, f)
					}
					return nil
				})
				if err != nil {
					t.Errorf("%s: %v", s, err)
				}
				if err := os.RemoveAll(out); err != nil {
					t.Error(err)
				}
			}
			if made == 0 {
				t.Errorf("no style of %s could be made", kind)
			}
		})
	}
}

// TestKitScenesCheck holds the companion scenes of kits that surround their camera, or scatter copies of a small prop far and wide, to a kiln check without warnings.
func TestKitScenesCheck(t *testing.T) {
	for _, args := range [][]string{{"arena", "-type", "lava-pit"}, {"island", "-type", "nordic"}, {"island", "-type", "volcanic"}, {"dungeon"}} {
		dir := t.TempDir()
		scene := filepath.Join(dir, "kit.scene.yaml")
		if code, stdout, stderr := clitest1.RunCapture(t, append([]string{"gen", "kit", args[0], "-o", filepath.Join(dir, "kit.glb"), "-scene", scene}, args[1:]...)...); code != clicore.ExitOK {
			t.Fatalf("%v: %s%s", args, stdout, stderr)
		}
		if code, stdout, stderr := clitest1.RunCapture(t, "check", scene); code != clicore.ExitOK || !strings.Contains(stdout, "ok; checked: ") || strings.Contains(stdout, "warning") {
			t.Errorf("check of the scene of %v:\n%s%s", args, stdout, stderr)
		}
	}
}
