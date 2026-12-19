package sceneparams

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewrinkle"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestSculptDetailFrameMatchesWorld checks that a primitive written in a turned, scaled frame carries its detail in that frame: the field is the one the same primitive gives written in sculpt space with the frame's rot, and its size, amplitude and scale multiplied by the frame's scale.
func TestSculptDetailFrameMatchesWorld(t *testing.T) {
	pos, rot, s := [3]float64{0.3, 0.2, -0.1}, [3]float64{0.4, -0.7, 0.25}, 1.5
	fx := newFrameXf(pos, rot, s)
	framed := `version: 1
resolution: 32
frames:
  - name: limb
    pos: ` + rvec(pos) + `
    rot: ` + rvec(rot) + `
    scale: 1.5
primitives:
  - shape: box
    frame: limb
    pos: [0.1, 0, 0]
    size: [0.3, 0.2, 0.25]
    detail:
      - {type: fbm, amplitude: 0.01, scale: 0.08, seed: 3}
      - {type: stripes, amplitude: 0.004, scale: 0.05, dir: [1, 1, 0]}
`
	world := `version: 1
resolution: 32
primitives:
  - shape: box
    pos: ` + rvec(fx.Point([3]float64{0.1, 0, 0})) + `
    rot: ` + rvec(rot) + `
    size: ` + rvec(scenesculpt.Scale3([3]float64{0.3, 0.2, 0.25}, s)) + `
    detail:
      - {type: fbm, amplitude: ` + rnum(0.01*s) + `, scale: ` + rnum(0.08*s) + `, seed: 3}
      - {type: stripes, amplitude: ` + rnum(0.004*s) + `, scale: ` + rnum(0.05*s) + `, dir: [1, 1, 0]}
`
	sameSDF(t, compileFrameSrc(t, framed, ""), compileFrameSrc(t, world, ""), 1e-9)
}

// detailWingSrc is a group of two members in the frame wing, with group detail, that the pose up turns about the frame's origin; nothing else is in the sculpt, so posing turns the whole field rigidly.
const detailWingSrc = `version: 1
resolution: 32
frames:
  - {name: wing, pos: [0.3, 0.1, 0]}
poses:
  up:
    wing: {rot: [0, 0, 0.5]}
groups:
  - name: g
    frame: wing
    detail:
      - {type: fbm, amplitude: 0.012, scale: 0.1, seed: 5}
primitives:
  - {shape: ellipsoid, group: g, pos: [0.2, 0, 0], radii: [0.25, 0.06, 0.15]}
  - {shape: sphere, group: g, pos: [0, 0, 0], radius: 0.1}
`

// TestSculptGroupDetailFollowsFrame checks that a group written in a frame carries its detail in that frame: posing the frame turns the detailed field with the members, so the posed field at the turned point equals the rest field at the point, where sculpt-space detail would make the pattern swim across the turned surface.
func TestSculptGroupDetailFollowsFrame(t *testing.T) {
	rest, up := compileFrameSrc(t, detailWingSrc, ""), compileFrameSrc(t, detailWingSrc, "up")
	turn := newFrameXf([3]float64{0.3, 0.1, 0}, [3]float64{0, 0, 0.5}, 1)
	rng := rand.New(rand.NewPCG(4, 11))
	near := 0
	for range 4000 {
		p := randomPoint(rng, rest)
		// The rest frame is a pure translation, so the frame point of p is p less the origin.
		q := turn.Point(scenecore3.Sub3(p, [3]float64{0.3, 0.1, 0}))
		a, b := rest.SDF(p[0], p[1], p[2]), up.SDF(q[0], q[1], q[2])
		if math.Abs(a-b) > 1e-9 {
			t.Fatalf("posed SDF at %v is %.12f, rest SDF at %v is %.12f: the group's detail did not turn with its frame", q, b, p, a)
		}
		if math.Abs(a) < 0.05 {
			near++
		}
	}
	if near < 100 {
		t.Fatalf("only %d points near the surface", near)
	}
}

// detailShellSrc is a sphere and a unit box in a separate group, sampled at the group's own resolution res, whose detail is the one layer written.
func detailShellSrc(layer string, res int) string {
	return fmt.Sprintf(`version: 1
resolution: 40
groups:
  - name: plate
    surface: separate
    resolution: %d
    detail:
      - %s
primitives:
  - {shape: sphere, pos: [-1.2, 0, 0], radius: 0.4}
  - {shape: box, group: plate, pos: [1, 0, 0], size: [1, 1, 1]}
`, res, layer)
}

// shellStripes raises the box's -Y face by about 0.28 m, beyond the padding of 0.16 m its own size gives the shell's grid at resolution 40.
const shellStripes = "{type: stripes, amplitude: 0.4, scale: 0.8, dir: [0, 1, 0]}"

// shellFBM is a layer of scale 0.6 m, which needs voxels of 0.15 m: resolution 40 samples it on the shell, resolution 12 does not.
const shellFBM = "{type: fbm, amplitude: 0.05, scale: 0.6, octaves: 1, seed: 2}"

// TestSculptDetailSeparateShell checks a separate group's detail: its shell's grid holds the whole displaced surface, even where the detail reaches beyond the padding the shell's own size gives, the shell's sparse extraction matches its dense sweep, and sculpt-detail-undersampled measures the layer against the shell's grid and names the group's resolution.
func TestSculptDetailSeparateShell(t *testing.T) {
	f := compileShellDoc(t, detailShellSrc(shellStripes, 40))
	sh := f.Shells[0].Field
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if b, nm := scenesculpt.CountOpenEdges(m.Indices); b > 0 || nm > 0 {
		t.Fatalf("%d boundary and %d non-manifold edges", b, nm)
	}
	// The grid's outermost samples lie outside the displaced surface.
	for _, x := range []int{0, sh.Nx} {
		for y := 0; y <= sh.Ny; y += 4 {
			for z := 0; z <= sh.Nz; z += 4 {
				if d := sh.SDF(sh.GridCoord(0, x), sh.GridCoord(1, y), sh.GridCoord(2, z)); d <= 0 {
					t.Fatalf("the shell grid's face sample (%d, %d, %d) is inside the displaced surface (%v)", x, y, z, d)
				}
			}
		}
	}
	got, gotBox, gotErr := sh.InternalPolygonize(scenesculpt.SculptMaxSampledTriangles)
	want, wantBox, _, wantErr := densePolygonize(sh)
	if fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || gotBox != wantBox {
		t.Fatalf("the shell's sparse extraction (%v) differs from its dense sweep (%v)", gotErr, wantErr)
	}

	src := detailShellSrc(shellFBM, 12)
	coarse := compileShellDoc(t, src)
	ds := scenevetclinic.SculptDetailDiagnostics("t.sculpt.yaml", []byte(src), coarse)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptDetailUndersampled || !strings.Contains(ds[0].Fix, `group "plate"'s resolution`) || !strings.Contains(ds[0].Message, "resolution 12") {
		t.Fatalf("got %v, want one undersampled warning on the shell's grid naming the group's resolution", ds)
	}
	if ds := scenevetclinic.SculptDetailDiagnostics("t.sculpt.yaml", []byte(detailShellSrc(shellFBM, 40)), compileShellDoc(t, detailShellSrc(shellFBM, 40))); len(ds) != 0 {
		t.Fatalf("at the group's resolution 40: %v", ds)
	}
}

// TestSculptDetailLensTubeMatchesDense checks detail on generated tubes with lens and ellipse sections: the sparse extraction matches the dense sweep, so the detail's reach widens the bounds of profiled tubes too, and the detail makes the surface differ from the plain tube.
func TestSculptDetailLensTubeMatchesDense(t *testing.T) {
	body := `version: 1
resolution: 48
mirror: x
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.15}
  - shape: tube
    from: [0.1, 0, 0]
    to: [0.5, 0.3, 0.1]
    radius: [[0, 0.04], [1, 0.01]]
    width: 0.12
    twist: [[0, 0], [1, 0.6]]
    section: lens
%s  - shape: tube
    from: [0, 0.1, 0]
    to: [0, 0.5, 0.05]
    radius: 0.03
    width: 0.08
    section: ellipse
%s`
	det := "    detail:\n      - {type: ridged, amplitude: 0.006, scale: 0.05, seed: 4}\n"
	f := detailSculpt(t, fmt.Sprintf(body, det, det), 0)
	plain := detailSculpt(t, fmt.Sprintf(body, "", ""), 0)
	got, gotBox, gotErr := f.Polygonize()
	want, wantBox, _, wantErr := densePolygonize(f)
	if gotErr != nil || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) || !reflect.DeepEqual(got, want) || gotBox != wantBox {
		t.Fatalf("sparse extraction (%v, %d vertices) differs from the dense sweep (%v, %d vertices)", gotErr, len(got.Positions), wantErr, len(want.Positions))
	}
	pm, _, err := plain.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(pm, got) {
		t.Fatal("the detail changed nothing")
	}
}

// TestSculptSharpDetail checks a sharp box with mesh detail: the extraction is closed, matches the dense sweep with its feature vertices, and still places feature vertices on the creases the detail leaves.
func TestSculptSharpDetail(t *testing.T) {
	f := detailSculpt(t, `version: 1
resolution: 40
primitives:
  - shape: box
    size: [0.6, 0.4, 0.5]
    k: 0
    sharp: true
    detail:
      - {type: fbm, amplitude: 0.01, scale: 0.15, octaves: 2}
`, 0)
	m, _, ext, err := f.PolygonizeStats()
	if err != nil {
		t.Fatal(err)
	}
	if ext.FeatureVertices == 0 {
		t.Fatal("no feature vertices on the detailed sharp box")
	}
	if b, nm := scenesculpt.CountOpenEdges(weldByPosition(m)); b > 0 || nm > 0 {
		t.Fatalf("%d boundary and %d non-manifold edges, welded by position", b, nm)
	}
	want, _, _, wantErr := densePolygonize(f)
	if wantErr != nil || !reflect.DeepEqual(m, want) {
		t.Fatalf("the sparse extraction differs from the dense sweep (%v)", wantErr)
	}
}

// TestSculptOwnersOnDetail checks that owners read the displaced surface: every vertex of a detailed sculpt has an owner, the detailed primitive owns its side, and no primitive is reported buried or fragmented.
func TestSculptOwnersOnDetail(t *testing.T) {
	src := `version: 1
resolution: 40
smoothness: 0.03
primitives:
  - {name: body, shape: sphere, radius: 0.3}
  - name: knob
    shape: ellipsoid
    pos: [0.3, 0, 0]
    radii: [0.15, 0.1, 0.1]
    detail:
      - {type: ridged, amplitude: 0.01, scale: 0.08}
`
	f := detailSculpt(t, src, 0)
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	sc := sceneclothedit2.WrapSculptAsScene("knob", []scenemodel.Part{{Mesh: m, Material: f.BaseMaterial()}})
	o, err := scenewrinkle.AnalyzeSculptOwners(sc, f, math3d.Mat4Identity(), []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if o.Owners[1].Vertices == 0 || o.Owners[0].Vertices == 0 {
		t.Fatalf("owners %+v, want both primitives to own vertices", o.Owners)
	}
	for _, d := range o.Diagnostics("t.sculpt.yaml", []byte(src), f, nil) {
		if d.Code == diag.CodeSculptPrimitiveBuried || d.Code == diag.CodeSculptFragment {
			t.Errorf("unexpected %s: %s", d.Code, d.Message)
		}
	}
}

// TestBakeSculptNormalsShells bakes a normal layer on a separate shell lying a few voxels from the main solid: each texel searches the field of its own surface on that surface's grid, so the shell's texels find its striped surface and the main solid's find the plain sphere, with no misses.
func TestBakeSculptNormalsShells(t *testing.T) {
	src := `version: 1
resolution: 40
groups:
  - name: plate
    surface: separate
    resolution: 32
    detail:
      - {type: stripes, layer: normal, amplitude: 0.004, scale: 0.06, dir: [0, 1, 0]}
primitives:
  - {shape: sphere, pos: [-0.25, 0, 0], radius: 0.2}
  - {shape: box, group: plate, pos: [0.15, 0, 0], size: [0.16, 0.4, 0.3]}
`
	f := compileShellDoc(t, src)
	sc, _, err := scenefloristry.BuildSculptShellScene("plate", f, scenesculpt.SculptSurfaceOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := scenemeshops.ApplyMeshModifiers(sc.Built, scenemesh.MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: 256, UnwrapAtlasMax: 256})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sceneclinic.PaintSculpt(sc, f, rep.Transform, true); err != nil {
		t.Fatal(err)
	}
	nm, err := scenepagoda.BakeSculptNormals(sc, f, rep.Transform, rep.UVAtlasSize)
	if err != nil {
		t.Fatal(err)
	}
	if nm.Misses != 0 || nm.Covered == 0 {
		t.Fatalf("report %+v, want every covered texel to find its surface", nm)
	}
	// Texels of the shell tilt with the stripes; texels of the sphere, which has no detail, stay within a few degrees of flat.
	d := sc.Built.Drawables[0]
	var meshes []render3d.Mesh
	for i := range d.Parts {
		meshes = append(meshes, d.Parts[i].Mesh)
	}
	owner, tris := scenesculpt.RasterizeAtlas(nm.Size, meshes)
	img := d.Parts[0].Material.NormalTexture.Image
	tilted, flatSphere, sphere := 0, 0, 0
	for o, own := range owner {
		if own < 0 {
			continue
		}
		x, y := o%nm.Size, o/nm.Size
		tr := tris[own]
		tag := sc.ShellTag(tr.Mesh, tr.Idx[0])
		_, _, b, _ := img.At(x, y).RGBA()
		nz := float64(b>>8)/255*2 - 1
		switch {
		case tag > 0 && nz < 0.97:
			tilted++
		case tag == 0:
			sphere++
			if nz > 0.99 {
				flatSphere++
			}
		}
	}
	if tilted < 100 || sphere == 0 || float64(flatSphere) < 0.95*float64(sphere) {
		t.Fatalf("%d shell texels tilted, %d of %d sphere texels flat: want the stripes on the shell and the sphere plain", tilted, flatSphere, sphere)
	}
}
