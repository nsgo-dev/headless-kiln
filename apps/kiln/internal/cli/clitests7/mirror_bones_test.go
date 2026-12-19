package clitests7

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mirrorBonesCommands mirrors a half box across X keeping +x with each command that copies skin weights to a mirrored half.
var mirrorBonesCommands = []string{"mirror", "symmetrize", "meshsymmetry", "meshmirror"}

type mirrorBonesDoc struct {
	clicore.JSONResult
	MirrorGroups     bool `json:"mirrorGroups"`
	BonePairs        int  `json:"bonePairs"`
	RemappedVertices int  `json:"remappedVertices"`
}

func runMirrorBones(t *testing.T, cmd, in, out string, extra ...string) (mirrorBonesDoc, string) {
	t.Helper()
	args := append([]string{cmd, in}, extra...)
	args = append(args, "-o", out, "-json")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("%v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc mirrorBonesDoc
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, stdout.String())
	}
	return doc, stdout.String()
}

// reloadSkinnedPart loads a written GLB and returns its one skinned drawable.
func reloadSkinnedPart(t *testing.T, path string) *scenemodel.Drawable {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload %s: %v", path, err)
	}
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Skin != nil && len(d.Parts) == 1 && d.Parts[0].Skin != nil {
			return d
		}
	}
	t.Fatalf("%s lost its skin", path)
	return nil
}

func TestMirrorBonesCLIRebindsByDefault(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "half.glb")
	// The seam vertices hang half on hand.L and half on spine, so a seam copy rebound to hand.R would show.
	clitest4.WriteSkinnedHalfBoxGLBWith(t, in, "hand.L", "hand.R", [4]uint16{1, 0}, math3d.Vec4{X: 0.5, Y: 0.5})

	for _, cmd := range mirrorBonesCommands {
		t.Run(cmd, func(t *testing.T) {
			out := filepath.Join(dir, cmd+".glb")
			doc, raw := runMirrorBones(t, cmd, in, out)
			if !doc.MirrorGroups || doc.BonePairs != 1 || doc.RemappedVertices == 0 || len(doc.Diagnostics) != 0 {
				t.Fatalf("report = %s, want the mirrored half rebound through 1 pair and no diagnostics", raw)
			}

			d := reloadSkinnedPart(t, out)
			p := d.Parts[0]
			name := func(j uint16) string { return d.Skin.Joints[j].Name }
			var neg, pos, seam int
			for i, v := range p.Mesh.Positions {
				j, w := p.Skin.Joints[i], p.Skin.Weights[i]
				switch {
				case v.X == 0:
					seam++
					got := map[string]float32{name(j[0]): w.X, name(j[1]): w.Y}
					if got["hand.L"] != 0.5 || got["spine"] != 0.5 {
						t.Errorf("seam vertex %d keeps %v, want hand.L and spine at 0.5 each", i, got)
					}
				case v.X > 0:
					pos++
					if name(j[0]) != "hand.L" {
						t.Errorf("kept vertex %d at %v follows %s, want hand.L", i, v, name(j[0]))
					}
				default:
					neg++
					if name(j[0]) != "hand.R" {
						t.Errorf("mirrored vertex %d at %v follows %s, want hand.R", i, v, name(j[0]))
					}
				}
			}
			if neg == 0 || pos == 0 || seam == 0 {
				t.Fatalf("%d mirrored, %d kept and %d seam vertices; want some of each", neg, pos, seam)
			}

			off := filepath.Join(dir, cmd+"-off.glb")
			if doc, raw := runMirrorBones(t, cmd, in, off, "-mirror-groups=false"); doc.MirrorGroups || doc.RemappedVertices != 0 {
				t.Fatalf("-mirror-groups=false report = %s, want no rebinding", raw)
			}
			dOff := reloadSkinnedPart(t, off)
			for i, v := range dOff.Parts[0].Mesh.Positions {
				if v.X < 0 && dOff.Skin.Joints[dOff.Parts[0].Skin.Joints[i][0]].Name != "hand.L" {
					t.Errorf("-mirror-groups=false: mirrored vertex %d does not keep hand.L", i)
				}
			}
		})
	}
}

func TestMirrorBonesCLIWarnsWithoutPairs(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "unpaired.glb")
	clitest4.WriteSkinnedHalfBoxGLBWith(t, in, "armA", "armB", [4]uint16{0}, math3d.Vec4{X: 1})

	for _, cmd := range mirrorBonesCommands {
		t.Run(cmd, func(t *testing.T) {
			doc, raw := runMirrorBones(t, cmd, in, filepath.Join(dir, cmd+".glb"))
			if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeMirrorBonesUnpaired || doc.Diagnostics[0].Severity != diag.Warning || doc.Diagnostics[0].Object != "body" {
				t.Fatalf("report = %s, want one %s warning for skin body", raw, diag.CodeMirrorBonesUnpaired)
			}
			if doc.BonePairs != 0 || doc.RemappedVertices != 0 {
				t.Fatalf("report = %s, want nothing rebound", raw)
			}

			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run([]string{cmd, in, "-o", filepath.Join(dir, cmd+"-text.glb")}, nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("text run exit=%d stderr=%s", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), diag.CodeMirrorBonesUnpaired) {
				t.Fatalf("text run stderr = %q, want the %s warning", stderr.String(), diag.CodeMirrorBonesUnpaired)
			}

			if doc, raw := runMirrorBones(t, cmd, in, filepath.Join(dir, cmd+"-off.glb"), "-mirror-groups=false"); len(doc.Diagnostics) != 0 {
				t.Fatalf("-mirror-groups=false report = %s, want no warning", raw)
			}
		})
	}
}

func TestMirrorBonesCLIRigidUnchanged(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rigid.glb")
	clitest2.WriteTransformedTestGLB(t, in, "rigid", clitest2.MakeCLIHalfBoxMesh(), math3d.TransformIdentity())

	for _, cmd := range mirrorBonesCommands {
		t.Run(cmd, func(t *testing.T) {
			def, off := filepath.Join(dir, cmd+".glb"), filepath.Join(dir, cmd+"-off.glb")
			_, rawDef := runMirrorBones(t, cmd, in, def)
			_, rawOff := runMirrorBones(t, cmd, in, off, "-mirror-groups=false")
			for _, key := range []string{"mirrorGroups", "skinnedParts", "bonePairs", "remappedVertices", "unpairedSkins"} {
				if strings.Contains(rawDef, `"`+key+`"`) {
					t.Errorf("rigid report carries %s:\n%s", key, rawDef)
				}
			}
			// The reports carry the paths JSON-encoded, which escapes the backslashes of Windows paths.
			jsonOff, _ := json.Marshal(off)
			jsonDef, _ := json.Marshal(def)
			if strings.ReplaceAll(rawOff, string(jsonOff), string(jsonDef)) != rawDef {
				t.Errorf("rigid reports differ:\n%s\n%s", rawDef, rawOff)
			}
			b1, _ := os.ReadFile(def)
			b2, _ := os.ReadFile(off)
			if len(b1) == 0 || !bytes.Equal(b1, b2) {
				t.Fatal("rigid output differs between the default and -mirror-groups=false")
			}
		})
	}
}
