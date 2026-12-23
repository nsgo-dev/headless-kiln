package blendtests

import (
	"math"
	"os"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendVolumes converts the volume fixture of package blendgen at the frame it was saved on, as Blender measured it, its OpenVDB files read beside it: each Volume to Mesh object draws the surface of its volume, as many quads as Blender's, and each volume is staged as a fog volume of the scene file whose density grid NSGo Game reads back as Blender holds it, shaded by its Principled Volume.
func TestConvertBlendVolumes(t *testing.T) {
	const dir = "../../../formats/blendgen/testdata"
	data, err := os.ReadFile(dir + "/volume_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	quads := map[string]int{"MeshSphere": 1490, "MeshCube": 782, "MeshTorus": 3010, "MeshTorusSize": 3132, "MeshTorusAmount": 1738, "MeshCloud": 456, "MeshDisplaced": 1764, "MeshPacked": 144, "MeshOffset": 72, "MeshUneven": 72, "MeshTurned": 72, "MeshCloudDisplaced": 386, "MeshOffsetSize": 108, "MeshSeq": 144}
	for _, n := range doc.Nodes {
		want, ok := quads[n.Name]
		if !ok {
			continue
		}
		delete(quads, n.Name)
		if n.Mesh < 0 {
			t.Errorf("%s draws no mesh", n.Name)
			continue
		}
		tris := 0
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			tris += len(p.Indices) / 3
		}
		if tris != 2*want {
			t.Errorf("%s draws %d triangles, want %d", n.Name, tris, 2*want)
		}
	}
	if len(quads) > 0 {
		t.Errorf("no meshes for %v", quads)
	}
	if want := (sceneimport.Drop{Kind: "object_type", Target: "Cloud", Detail: "a volume has no glTF counterpart, so the GLB keeps only its node; kiln import draws its density grid as a fog volume of the scene file"}); !slices.Contains(rep.Dropped, want) {
		t.Errorf("report does not drop %+v", want)
	}
	for _, d := range rep.Dropped {
		if d.Kind == "modifier" {
			t.Errorf("modifier dropped: %+v", d)
		}
	}

	if rep.Stage == nil || !rep.Stage.Stages() {
		t.Fatal("nothing staged")
	}
	_, objects, files := rep.Stage.Docs(1, [3]float64{}, "world.hdr", "vol.", map[string]bool{})
	fsys := fstest.MapFS{}
	for _, f := range files {
		fsys[f.Path] = &fstest.MapFile{Data: f.Data}
	}
	var ids []string
	for _, o := range objects {
		if o.FogVolume != nil {
			ids = append(ids, o.ID)
		}
	}
	if want := []string{"Packed", "VolSphere", "VolCube", "VolTorus", "Cloud", "CloudDisplaced", "Offset", "Uneven", "Turned", "Seq", "VolDisplaced"}; !sameSet(ids, want) {
		t.Errorf("fog volumes %v, want %v", ids, want)
	}
	scene := &sceneformat.SceneDoc{Version: 4, Name: "volumes", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: objects}}}
	if err := sceneformat.Validate(scene); err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(scene, scene3d.NewScene().Root(), scenemodel.NewAssets(fsys))
	if err != nil {
		t.Fatal(err)
	}
	var cloud *scenemodel.FogVolume
	for _, fv := range built.FogVolumes {
		if fv.Object == "Cloud" {
			cloud = fv
		}
	}
	if cloud == nil || cloud.DensityGrid == nil {
		t.Fatalf("no density grid for Cloud: %+v", cloud)
	}
	// The Principled Volume's density of 2, colour (0.8, 0.6, 0.4) and absorption colour 0.25 take out (1.8, 1.6, 1.4) per unit of the grid and scatter (1.6, 1.2, 0.8); it emits (1, 0.5, 0.2) at 0.5.
	fv := cloud.Doc
	if d := *fv.Density; math.Abs(float64(d)-1.6) > 1e-5 || fv.Color != "#f2e1c7" || fv.Emission != "#986e47" || math.Abs(float64(fv.Anisotropy)-0.3) > 1e-6 {
		t.Errorf("fog volume %+v, density %g", fv, *fv.Density)
	}
	if g := cloud.DensityGrid; g.NX != 12 || g.NY != 12 || g.NZ != 12 {
		t.Errorf("grid %dx%dx%d, want 12 voxels a side: the 10 the cloud fills and one more of nothing at each end", g.NX, g.NY, g.NZ)
	}
	rv, ok := cloud.RuntimeVolume()
	if !ok {
		t.Fatal("no runtime volume")
	}
	medium, err := rv.Medium()
	if err != nil {
		t.Fatal(err)
	}
	// The cloud's voxel (i, j, k) is at Blender (-4 + 0.1i, 0.1j, 0.1k), (-4 + 0.1i, 0.1k, -0.1j) in the GLB's frame, and holds 1 less its distance from the centre at 5.5 over 5.5.
	for _, v := range [][3]int{{6, 6, 6}, {2, 5, 8}, {9, 3, 4}} {
		local := cloud.Node.WorldToLocal(math3d.Vec3{X: float32(-4 + 0.1*float64(v[0])), Y: float32(0.1 * float64(v[2])), Z: float32(-0.1 * float64(v[1]))})
		r := math.Sqrt(sq(float64(v[0])-5.5)+sq(float64(v[1])-5.5)+sq(float64(v[2])-5.5)) / 5.5
		want := 1.6 * max(0, 1-r)
		if got := medium.Extinction(math3d.Vec3{X: 2 * local.X, Y: 2 * local.Y, Z: 2 * local.Z}); math.Abs(float64(got)-want) > 1e-4 {
			t.Errorf("voxel %v: extinction %g, want %g", v, got, want)
		}
	}
}

func sq(x float64) float64 { return x * x }

func sameSet(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
