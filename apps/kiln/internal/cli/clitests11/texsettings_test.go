package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

func TestTexsettingsCLI(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"texsettings", "-targets", "mobile=astc4x4:512,desktop=bc7:1024", "-preview", "-json", dir}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clitintmask.TexsettingsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Engine != "nsgo" || len(doc.Models) != 1 || doc.Models[0] != glb || len(doc.Textures) != 3 || doc.Conflicts != 1 {
		t.Fatalf("doc = %s", stdout.String())
	}
	if doc.Textures[0].Role != "color" || doc.Textures[1].Role != "normal" || doc.Textures[2].Conflict == "" {
		t.Fatalf("roles = %s", stdout.String())
	}
	for _, tex := range doc.Textures {
		if tex.Targets[0].PSNR == nil || tex.Targets[1].PSNR == nil {
			t.Fatalf("%s: no preview", tex.File)
		}
		data, err := os.ReadFile(tex.File + importsettings.Suffix)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := importsettings.Parse(data); err != nil {
			t.Fatalf("%s: %v", tex.File, err)
		}
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"texsettings", "-engine", "godot", glb}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("godot exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("conflict: ")) || !bytes.Contains(stdout.Bytes(), []byte("RGTC")) {
		t.Fatalf("text output:\n%s", stdout.String())
	}
}

func TestTexsettingsUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glb := clitest4.TexsettingsTestGLB(t, dir)
	for _, args := range [][]string{
		{"texsettings"},
		{"texsettings", "-engine", "blender", glb},
		{"texsettings", "-targets", "console=bc7", glb},
		{"texsettings", "-targets", "desktop=bc5", glb},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"texsettings", filepath.Join(dir, "missing.glb")}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Errorf("missing file: exit %d, want ExitFailed", code)
	}
}
