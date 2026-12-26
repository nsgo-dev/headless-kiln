package clitests6

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestIconSingleAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	swordPath := filepath.Join(dir, "sword.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", "sword", "-o", swordPath); code != clicore.ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}

	out1 := filepath.Join(dir, "sword1.png")
	code, stdout1, stderr1 := clitest1.RunCapture(t, "icon",
		"-size", "64",
		"-yaw", "35",
		"-pitch", "20",
		"-roll", "30",
		"-pad", "0.12",
		"-outline", "2",
		"-outline-color", "#101018",
		"-drop-shadow",
		"-rarity", "legendary",
		"-json",
		"-o", out1,
		swordPath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("icon run 1 failed (%d): %s", code, stderr1)
	}

	var doc1 clicore.IconResult
	if err := json.Unmarshal([]byte(stdout1), &doc1); err != nil {
		t.Fatalf("unmarshal icon json: %v\n%s", err, stdout1)
	}
	if !doc1.OK {
		t.Fatalf("expected ok=true, got %+v", doc1)
	}
	if doc1.Command != "icon" {
		t.Errorf("command = %q, want icon", doc1.Command)
	}
	if doc1.Device != "cpu" {
		t.Errorf("default device = %q, want cpu", doc1.Device)
	}
	if doc1.StudioPreset != "product" {
		t.Errorf("default studioPreset = %q, want product", doc1.StudioPreset)
	}
	if doc1.Size != 64 || doc1.Rarity != "legendary" || doc1.Outline != 2 || doc1.OutlineColor != "#101018" || !doc1.DropShadow || !doc1.Trim {
		t.Errorf("unexpected icon metadata: %+v", doc1)
	}
	if doc1.Output != out1 || doc1.Count != 1 || len(doc1.Icons) != 1 {
		t.Errorf("unexpected output/icons: output=%q count=%d len=%d", doc1.Output, doc1.Count, len(doc1.Icons))
	}
	if doc1.FillRatio <= 0 || doc1.FillRatio > 1 {
		t.Errorf("fillRatio = %v, want in (0, 1]", doc1.FillRatio)
	}
	if doc1.PixelHash == "" {
		t.Error("expected non-empty pixelHash")
	}

	raw1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read icon1 png: %v", err)
	}
	img1, err := png.Decode(bytes.NewReader(raw1))
	if err != nil {
		t.Fatalf("decode icon1 png: %v", err)
	}
	if img1.Bounds().Dx() != 64 || img1.Bounds().Dy() != 64 {
		t.Fatalf("png size = %v, want 64x64", img1.Bounds().Size())
	}

	// Second run must be bit-exact deterministic under default -device cpu.
	out2 := filepath.Join(dir, "sword2.png")
	code, stdout2, stderr2 := clitest1.RunCapture(t, "icon",
		"-size", "64",
		"-yaw", "35",
		"-pitch", "20",
		"-roll", "30",
		"-pad", "0.12",
		"-outline", "2",
		"-outline-color", "#101018",
		"-drop-shadow",
		"-rarity", "legendary",
		"-json",
		"-o", out2,
		swordPath,
	)
	if code != clicore.ExitOK {
		t.Fatalf("icon run 2 failed (%d): %s", code, stderr2)
	}
	var doc2 clicore.IconResult
	if err := json.Unmarshal([]byte(stdout2), &doc2); err != nil {
		t.Fatalf("unmarshal icon run 2: %v", err)
	}
	if doc1.PixelHash != doc2.PixelHash {
		t.Errorf("non-deterministic pixelHash: %s != %s", doc1.PixelHash, doc2.PixelHash)
	}
	raw2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read icon2 png: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Error("expected identical PNG bytes across two CPU runs")
	}
}

func TestIconTrimAndRarityTransparency(t *testing.T) {
	dir := t.TempDir()
	swordPath := filepath.Join(dir, "sword.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", "sword", "-o", swordPath); code != clicore.ExitOK {
		t.Fatalf("weapon sword failed (%d): %s", code, stderr)
	}

	trimmedOut := filepath.Join(dir, "trimmed.png")
	code, stdoutT, stderrT := clitest1.RunCapture(t, "icon", "-size", "64", "-trim=true", "-json", "-o", trimmedOut, swordPath)
	if code != clicore.ExitOK {
		t.Fatalf("trimmed icon failed (%d): %s", code, stderrT)
	}
	var docT clicore.IconResult
	if err := json.Unmarshal([]byte(stdoutT), &docT); err != nil {
		t.Fatalf("unmarshal trimmed json: %v", err)
	}

	untrimmedOut := filepath.Join(dir, "untrimmed.png")
	code, stdoutU, stderrU := clitest1.RunCapture(t, "icon", "-size", "64", "-trim=false", "-json", "-o", untrimmedOut, swordPath)
	if code != clicore.ExitOK {
		t.Fatalf("untrimmed icon failed (%d): %s", code, stderrU)
	}
	var docU clicore.IconResult
	if err := json.Unmarshal([]byte(stdoutU), &docU); err != nil {
		t.Fatalf("unmarshal untrimmed json: %v", err)
	}

	if docT.PixelHash == docU.PixelHash {
		t.Error("expected -trim=true and -trim=false to produce different images")
	}
	if docT.FillRatio < docU.FillRatio {
		t.Errorf("expected trimmed fillRatio (%v) >= untrimmed (%v)", docT.FillRatio, docU.FillRatio)
	}

	// Default rarity=none should keep transparent background corners.
	rawT, err := os.ReadFile(trimmedOut)
	if err != nil {
		t.Fatalf("read trimmed png: %v", err)
	}
	imgT, err := png.Decode(bytes.NewReader(rawT))
	if err != nil {
		t.Fatalf("decode trimmed png: %v", err)
	}
	_, _, _, a := imgT.At(0, 0).RGBA()
	if a != 0 {
		t.Errorf("expected transparent corner on rarity=none, got alpha=%d", a)
	}
}

func TestIconBatchDirectory(t *testing.T) {
	dir := t.TempDir()
	inDir := filepath.Join(dir, "weapons")
	outDir := filepath.Join(dir, "icons")
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, w := range []string{"sword", "shield"} {
		glb := filepath.Join(inDir, w+".glb")
		if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "weapon", "-type", w, "-o", glb); code != clicore.ExitOK {
			t.Fatalf("weapon %s failed (%d): %s", w, code, stderr)
		}
	}
	// Non-.glb files in the directory must be ignored.
	if err := os.WriteFile(filepath.Join(inDir, "notes.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := clitest1.RunCapture(t, "icon",
		"-size", "64",
		"-outline", "1",
		"-rarity", "rare",
		"-out-dir", outDir,
		"-json",
		inDir,
	)
	if code != clicore.ExitOK {
		t.Fatalf("batch icon failed (%d): %s", code, stderr)
	}
	var doc clicore.IconResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal batch json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.Count != 2 || len(doc.Icons) != 2 {
		t.Fatalf("unexpected batch doc: %+v", doc)
	}
	if doc.OutDir != outDir {
		t.Errorf("outDir = %q, want %q", doc.OutDir, outDir)
	}
	// Entries must be sorted alphabetically: shield.png, sword.png.
	wantOutputs := []string{
		filepath.Join(outDir, "shield.png"),
		filepath.Join(outDir, "sword.png"),
	}
	for i, want := range wantOutputs {
		entry := doc.Icons[i]
		if entry.Output != want {
			t.Errorf("icons[%d].output = %q, want %q", i, entry.Output, want)
		}
		if entry.Size != 64 || entry.FillRatio <= 0 || entry.PixelHash == "" {
			t.Errorf("icons[%d] invalid metrics: %+v", i, entry)
		}
		raw, err := os.ReadFile(entry.Output)
		if err != nil {
			t.Fatalf("read batch icon %s: %v", entry.Output, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode batch icon %s: %v", entry.Output, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Errorf("batch icon %s size = %v, want 64x64", entry.Output, img.Bounds().Size())
		}
	}
}

func TestIconValidationErrors(t *testing.T) {
	dir := t.TempDir()
	emptyDir := filepath.Join(dir, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing arg", []string{"icon"}, clicore.ExitUsage},
		{"bad rarity", []string{"icon", "-rarity", "mythic", "a.glb"}, clicore.ExitUsage},
		{"bad outline color", []string{"icon", "-outline-color", "xyz", "a.glb"}, clicore.ExitUsage},
		{"bad pad", []string{"icon", "-pad", "0.9", "a.glb"}, clicore.ExitUsage},
		{"o with dir", []string{"icon", "-o", filepath.Join(dir, "x.png"), emptyDir}, clicore.ExitUsage},
		{"empty dir", []string{"icon", "-out-dir", filepath.Join(dir, "out"), emptyDir}, clicore.ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d", code, tc.wantCode)
			}
		})
	}
}
