package clitests5

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestGLBOptTexturesOnly(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	if code, _, stderr := clitest1.RunCapture(t, "export", clitest4.WriteTexturedBoxScene(t, dir), "-o", in); code != clicore.ExitOK {
		t.Fatalf("export: exit %d, stderr=%s", code, stderr)
	}
	inBytes, err := os.ReadFile(in)
	if err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) (climesh.GlboptResult, []byte) {
		t.Helper()
		out := filepath.Join(dir, name)
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"glbopt", in, "-o", out, "-json", "-textures-only"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("glbopt -textures-only %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc climesh.GlboptResult
		clitest1.DecodeOne(t, stdout, &doc)
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return doc, b
	}

	// Without texture flags the file is copied as it is.
	if doc, b := run("same.glb"); !bytes.Equal(b, inBytes) || doc.Textures != nil || !doc.Passed {
		t.Fatalf("-textures-only alone changed the file: %+v", doc.Textures)
	}

	// -max-texture takes sizes below 16, -pow2 rounds each side down and auto writes the opaque base colour as JPEG and the normal map as PNG.
	doc, b := run("auto.glb", "-max-texture", "10", "-pow2", "-texture-format", "auto")
	if doc.Textures == nil || len(doc.Textures.Changed) != 2 {
		t.Fatalf("textures = %+v, want both maps rewritten", doc.Textures)
	}
	for _, c := range doc.Textures.Changed {
		want := map[string]string{"baseColor": "image/jpeg", "normal": "image/png"}[c.Role]
		if c.MimeType != want || c.From != [2]int{64, 48} || c.To != [2]int{8, 8} {
			t.Errorf("%s map: %+v, want 64x48 -> 8x8 %s", c.Role, c, want)
		}
	}
	if doc.BytesBefore != len(inBytes) || doc.BytesAfter != len(b) {
		t.Errorf("bytes %d -> %d, want %d -> %d", doc.BytesBefore, doc.BytesAfter, len(inBytes), len(b))
	}
	// The geometry is the input's, byte for byte.
	inDoc, _ := clitest2.GlbParts(t, in)
	outDoc, _ := clitest2.GlbParts(t, filepath.Join(dir, "auto.glb"))
	for _, key := range []string{"accessors", "meshes", "nodes", "materials"} {
		if !bytes.Equal(inDoc[key], outDoc[key]) {
			t.Errorf("%s changed:\n%s\n%s", key, inDoc[key], outDoc[key])
		}
	}

	// -jpeg-quality sets the quality of the JPEG maps.
	hi, _ := run("q90.glb", "-texture-format", "jpeg")
	lo, _ := run("q20.glb", "-texture-format", "jpeg", "-jpeg-quality", "20")
	if len(hi.Textures.Changed) != 1 || len(lo.Textures.Changed) != 1 || lo.Textures.Changed[0].BytesAfter >= hi.Textures.Changed[0].BytesAfter {
		t.Errorf("-jpeg-quality 20 wrote %+v, quality 90 %+v", lo.Textures.Changed, hi.Textures.Changed)
	}

	for _, args := range [][]string{
		{"glbopt", in, "-textures-only", "-dedup-verts=false", "-o", filepath.Join(dir, "x.glb")},
		{"glbopt", in, "-textures-only", "-max-joints", "4", "-o", filepath.Join(dir, "x.glb")},
		{"glbopt", clitest4.WriteTexturedBoxScene(t, t.TempDir()), "-textures-only", "-o", filepath.Join(dir, "x.glb")},
		{"glbopt", in, "-jpeg-quality", "101", "-o", filepath.Join(dir, "x.glb")},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
