package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestTexCookieCLI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "window.png")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"texcookie", "-preset", "window", "-size", "48", "-count", "3", "-rows", "2", "-out", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc clitintmask.TexcookieResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.Kind != "spot" || doc.Width != 48 || doc.Count != 3 || doc.Rows != 2 || len(doc.Files) != 1 {
		t.Fatalf("doc %+v", doc)
	}
	if img := clitest3.ReadTestNRGBA(t, out); img.Bounds().Dx() != 48 || img.NRGBAAt(0, 0).R != 0 {
		t.Fatalf("cookie %v corner %v", img.Bounds(), img.NRGBAAt(0, 0))
	}

	stdout.Reset()
	faces := filepath.Join(dir, "faces")
	if code := cliassetgraph.Run([]string{"texcookie", "-preset", "foliage", "-kind", "point", "-size", "16", "-layout", "faces", "-out-dir", faces, "-prefix", "leaf", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("faces exit %d: %s", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(faces, "leaf_nz.png")); err != nil {
		t.Fatal(err)
	}

	for _, bad := range [][]string{
		{"texcookie", "-out", out, "-kind", "area"},
		{"texcookie", "-out", out, "-softness", "3"},
		{"texcookie", "-kind", "point", "-layout", "faces", "-out", out},
		{"texcookie", "-kind", "point", "-layout", "sphere", "-out", out},
		{"texcookie"},
	} {
		stdout.Reset()
		if code := cliassetgraph.Run(bad, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", bad, code)
		}
	}
}

func TestTexIESCLI(t *testing.T) {
	dir := t.TempDir()
	ies := filepath.Join(dir, "down.ies")
	src := "IESNA:LM-63-2002\n[TEST] kiln\nTILT=NONE\n1 1000 1 5 1 1 2 0.1 0.1 0\n1 1 20\n0 22.5 45 67.5 90\n0\n1000 800 400 100 0\n"
	if err := os.WriteFile(ies, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"texies", ies, "-out-dir", dir, "-outputs", "profile,spot,cube", "-spot-size", "32", "-cube-size", "16", "-layout", "strip", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.TexiesResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.PeakCandela != 1000 || doc.Symmetry != "rotational" || len(doc.Outputs) != 3 || doc.Outputs[2].Width != 96 {
		t.Fatalf("doc %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, "down_profile.png")); err != nil {
		t.Fatal(err)
	}

	bad := filepath.Join(dir, "bad.ies")
	if err := os.WriteFile(bad, []byte(strings.Replace(src, "TILT=NONE", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"texies", bad, "-out-dir", dir, "-json"}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stdout.String(), "TILT") {
		t.Fatalf("malformed file: exit %d, %s", code, stdout.String())
	}
	for _, args := range [][]string{
		{"texies", ies},
		{"texies", ies, "-out-dir", dir, "-outputs", "hologram"},
		{"texies", ies, "-out-dir", dir, "-latlong", "256"},
		{"texies", ies, "-out-dir", dir, "-spot-angle", "89"},
	} {
		stdout.Reset()
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}
