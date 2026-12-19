package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestSocketCLIAddListRemoveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest3.WriteSocketTestGLB(t, dir, "hero.glb", [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.7, 0.2}, true)
	outPath := filepath.Join(dir, "hero-sockets.glb")
	manifestPath := filepath.Join(dir, "sockets.json")

	// 1. Add two sockets via CLI and export manifest.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"socket",
		"-add", "socket_sword:RightHand:0,0.02,0.05:0,90,0",
		"-add", "socket_aura::0,1.0,0",
		"-manifest", manifestPath,
		"-validate",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln socket -add failed (code %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res cliuv.SocketResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("parse json output: %v\n%s", err, stdout.String())
	}
	if !res.OK || len(res.Added) != 2 || len(res.Sockets) != 2 || res.Validation == nil || !res.Validation.Passed {
		t.Fatalf("unexpected socketResult: %+v", res)
	}

	// Verify GLB round-trips through gltf.Load.
	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	gd, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outPath): %v", err)
	}
	if len(gd.Meshes) != 1 || len(gd.Skins) != 1 || len(gd.Materials) != 1 {
		t.Errorf("expected preserved mesh/skin/material, got meshes=%d skins=%d mats=%d", len(gd.Meshes), len(gd.Skins), len(gd.Materials))
	}

	// Verify manifest JSON file.
	mBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var mf authormeshislands.SocketManifest
	if err := json.Unmarshal(mBytes, &mf); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if mf.Version != 1 || mf.Coordinate != "gltf-yup-rh" || len(mf.Sockets) != 2 {
		t.Fatalf("unexpected manifest: %+v", mf)
	}

	// 2. List in text mode.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"socket", "-list", outPath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln socket -list failed (code %d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "socket_sword") || !strings.Contains(stdout.String(), "RightHand [bone]") {
		t.Errorf("expected socket_sword parented to RightHand [bone] in list output, got:\n%s", stdout.String())
	}

	// 3. Remove one socket.
	outRemoved := filepath.Join(dir, "hero-removed.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"socket", "-remove", "socket_aura", "-o", outRemoved, "-json", outPath}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln socket -remove failed (code %d): %s", code, stderr.String())
	}
	var remRes cliuv.SocketResult
	if err := json.Unmarshal(stdout.Bytes(), &remRes); err != nil {
		t.Fatal(err)
	}
	if !remRes.OK || len(remRes.Removed) != 1 || len(remRes.Sockets) != 1 || remRes.Sockets[0].Name != "socket_sword" {
		t.Fatalf("unexpected remove result: %+v", remRes)
	}
}

func TestSocketCLIAutoAllPresets(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		preset    string
		rigged    bool
		minP      [3]float32
		maxP      [3]float32
		wantCount int
	}{
		{"character", true, [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.7, 0.2}, 9},
		{"character", false, [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.7, 0.2}, 9},
		{"weapon", false, [3]float32{-0.06, 0, -0.02}, [3]float32{0.06, 1.1, 0.02}, 6},
		{"vehicle", false, [3]float32{-1.0, 0, -2.0}, [3]float32{1.0, 1.4, 2.0}, 9},
		{"prop", false, [3]float32{-0.4, 0, -0.4}, [3]float32{0.4, 0.8, 0.4}, 4},
	}

	for _, tc := range cases {
		tag := tc.preset
		if tc.rigged {
			tag += "-rigged"
		}
		inPath := clitest3.WriteSocketTestGLB(t, dir, tag+".glb", tc.minP, tc.maxP, tc.rigged)
		outPath := filepath.Join(dir, tag+"-out.glb")
		mfPath := filepath.Join(dir, tag+"-sockets.json")

		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{
			"socket", "-auto", tc.preset, "-validate", "-manifest", mfPath, "-o", outPath, "-json", inPath,
		}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("kiln socket -auto %s failed (code %d): stderr=%s stdout=%s", tag, code, stderr.String(), stdout.String())
		}
		var res cliuv.SocketResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("%s json unmarshal: %v", tag, err)
		}
		if !res.OK || len(res.Sockets) != tc.wantCount || res.Validation == nil || !res.Validation.Passed {
			t.Errorf("%s: got ok=%v count=%d val=%+v, want count=%d", tag, res.OK, len(res.Sockets), res.Validation, tc.wantCount)
		}
		if tc.rigged {
			for _, s := range res.Sockets {
				if !s.ParentIsBone {
					t.Errorf("%s: expected socket %q parented to bone, got parent=%q", tag, s.Name, s.Parent)
				}
			}
		}
	}
}

func TestSocketCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest3.WriteSocketTestGLB(t, dir, "prop.glb", [3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, false)

	badCalls := [][]string{
		{"socket"},
		{"socket", "not-a-glb.obj"},
		{"socket", "-auto", "spaceship", inPath},
		{"socket", "-add", "bad:root:1,2", inPath},
		{"socket", "-manifest", filepath.Join(dir, "bad.txt"), inPath},
		{"socket", "-o", filepath.Join(dir, "bad.obj"), inPath},
	}
	for _, args := range badCalls {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
