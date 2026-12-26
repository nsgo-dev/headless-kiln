package clitests14

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeUVChannelGLB writes a prop of two quads: Wall_Concrete with TEXCOORD_0 and TEXCOORD_1 and Trim_Metal with TEXCOORD_0 alone.
func writeUVChannelGLB(t *testing.T, path string) (uv0, uv1 []math3d.Vec2) {
	t.Helper()
	uv0 = []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	uv1 = []math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.5, Y: 0.2}, {X: 0.5, Y: 0.8}, {X: 0.1, Y: 0.8}}
	quad := func(u0, u1 []math3d.Vec2) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       u0,
			UV2s:      u1,
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "prop",
			Parts: []scenemodel.Part{
				{Mesh: quad(uv0, uv1), MeshID: 0, MaterialID: 0, Material: scenemodel.Material{Name: "Wall_Concrete", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.7}},
				{Mesh: quad(uv0, nil), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "Trim_Metal", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Metallic: 0.9, Roughness: 0.2}},
			},
		}},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
	return uv0, uv1
}

// primitiveAttributes returns the attribute names of each primitive of the GLB at path, in mesh then primitive order.
func primitiveAttributes(t *testing.T, path string) [][]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := int(raw[12]) | int(raw[13])<<8 | int(raw[14])<<16 | int(raw[15])<<24
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(raw[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			var names []string
			for k := range p.Attributes {
				names = append(names, k)
			}
			slices.Sort(names)
			out = append(out, names)
		}
	}
	return out
}

// TestUVFixChannelOps covers the channel copy, swap and move kiln meshuvcopy did, which edit only the GLB's TEXCOORD attributes.
func TestUVFixChannelOps(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	uv0, uv1 := writeUVChannelGLB(t, inPath)
	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}

	// -copy-uv 0:1 -only-missing fills Trim_Metal's TEXCOORD_1 and keeps Wall_Concrete's.
	outCopy := filepath.Join(dir, "copy.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"uvfix", inPath, "-copy-uv", "0:1", "-only-missing", "-json", "-o", outCopy}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("uvfix -copy-uv 0:1 -only-missing exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc clitexpack.UvfixResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	op := doc.ChannelOp
	if !doc.OK || doc.File != outCopy || op == nil || op.Mode != "copy" || op.From != 0 || op.To != 1 || op.TotalPrimitives != 2 || op.ModifiedPrimitives != 1 || op.SkippedPrimitives != 1 {
		t.Fatalf("unexpected report: %+v channelOp %+v", doc, op)
	}
	copied, err := os.ReadFile(outCopy)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := gltf.Load(copied, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if !slices.Equal(parsed.Meshes[0].Primitives[0].TexCoords1, uv1) || !slices.Equal(parsed.Meshes[0].Primitives[1].TexCoords1, uv0) {
		t.Fatal("-copy-uv 0:1 -only-missing should keep Wall_Concrete's UV1 and copy Trim_Metal's UV0")
	}
	if got, want := len(copied), len(inBytes); got > want+64 {
		t.Fatalf("channel copy rewrote the buffers: %d bytes from %d", got, want)
	}

	// -swap-uv -match wall swaps only Wall_Concrete's channels.
	outSwap := filepath.Join(dir, "swap.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"uvfix", inPath, "-swap-uv", "-match", "wall", "-o", outSwap}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("uvfix -swap-uv -match exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "1/2 primitives modified") {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
	swapped, err := os.ReadFile(outSwap)
	if err != nil {
		t.Fatal(err)
	}
	parsedSwap, err := gltf.Load(swapped, nil)
	if err != nil {
		t.Fatalf("gltf.Load swap: %v", err)
	}
	if !slices.Equal(parsedSwap.Meshes[0].Primitives[0].TexCoords0, uv1) || !slices.Equal(parsedSwap.Meshes[0].Primitives[0].TexCoords1, uv0) {
		t.Fatal("Wall_Concrete UVs not swapped")
	}

	// -move-uv 1:2 and -swap-uv=0:3 reach the channels past TEXCOORD_1.
	outMove := filepath.Join(dir, "move.glb")
	if code := cliassetgraph.Run([]string{"uvfix", inPath, "-move-uv", "1:2", "-o", outMove}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("uvfix -move-uv 1:2 exit %d: %s", code, stderr.String())
	}
	if got := primitiveAttributes(t, outMove); !slices.Equal(got[0], []string{"NORMAL", "POSITION", "TEXCOORD_0", "TEXCOORD_2"}) || !slices.Equal(got[1], []string{"NORMAL", "POSITION", "TEXCOORD_0"}) {
		t.Fatalf("-move-uv 1:2 attributes %v", got)
	}
	outSwap3 := filepath.Join(dir, "swap3.glb")
	if code := cliassetgraph.Run([]string{"uvfix", outMove, "-swap-uv=2:0", "-o", outSwap3}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("uvfix -swap-uv=2:0 exit %d: %s", code, stderr.String())
	}
	if got := primitiveAttributes(t, outSwap3); !slices.Equal(got[0], []string{"NORMAL", "POSITION", "TEXCOORD_0", "TEXCOORD_2"}) || !slices.Equal(got[1], []string{"NORMAL", "POSITION", "TEXCOORD_2"}) {
		t.Fatalf("-swap-uv=2:0 attributes %v", got)
	}

	outPath := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{"uvfix", inPath, "-copy-uv", "0:0", "-o", outPath},
		{"uvfix", inPath, "-copy-uv", "0:4", "-o", outPath},
		{"uvfix", inPath, "-move-uv", "-1:1", "-o", outPath},
		{"uvfix", inPath, "-swap-uv=1", "-o", outPath},
		{"uvfix", inPath, "-only-missing", "-o", outPath},
		{"uvfix", inPath, "-match", "wall", "-swap-uv", "-flip-v", "-o", outPath},
		{"uvfix", inPath, "-copy-uv", "0:2", "-flip-v", "-o", outPath},
		{"uvfix", inPath, "-copy-uv", "0:2", "-move-uv", "1:3", "-o", outPath},
		{"uvfix", filepath.Join(dir, "prop.obj"), "-move-uv", "1:2", "-o", outPath},
		{"meshuvcopy", inPath, "-o", outPath},
	} {
		var outBuf, errBuf bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &outBuf, &errBuf); code != clicore.ExitUsage {
			t.Fatalf("args %v: exit %d, want usage; stderr=%s", args, code, errBuf.String())
		}
	}
	var outBuf, errBuf bytes.Buffer
	if code := cliassetgraph.Run([]string{"uvfix", filepath.Join(dir, "missing.glb"), "-move-uv", "1:2", "-o", outPath}, nil, &outBuf, &errBuf); code != clicore.ExitFailed {
		t.Fatalf("missing input: exit %d, want failure; stderr=%s", code, errBuf.String())
	}
}
