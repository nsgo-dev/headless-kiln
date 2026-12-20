package authornormal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
)

// matxReadTree reads every file under out, keyed by its slash path, with the machine-specific paths of materials.json and textures/manifest.json blanked.
func matxReadTree(t *testing.T, out string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(out, p)
		switch filepath.ToSlash(rel) {
		case "materials.json":
			var rep MaterialExportReport
			if err := json.Unmarshal(data, &rep); err != nil {
				return err
			}
			rep.Model, rep.OutDir = "", ""
			data, _ = json.Marshal(rep)
		case "textures/manifest.json":
			var m authorglb.GLBTexManifest
			if err := json.Unmarshal(data, &m); err != nil {
				return err
			}
			m.Source = ""
			data, _ = json.Marshal(m)
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// matxTreeDigest is a SHA-256 over the files of an export, in path order.
func matxTreeDigest(files map[string][]byte) string {
	h := sha256.New()
	for _, k := range authorglb.SortedKeys(files) {
		h.Write([]byte(k + "\x00"))
		h.Write(files[k])
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// matxDigestTargets are the targets the digests were taken over: every target but nsgo, which came later.
func matxDigestTargets() []string {
	return slices.DeleteFunc(slices.Clone(MaterialExportTargets), func(t string) bool { return t == MatExportNSGo })
}

// TestExportMaterialsNoRoleUnchanged holds the export of a model without shading roles to the bytes it had before roles existed: the digest was taken from the exporter on main.
func TestExportMaterialsNoRoleUnchanged(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	if _, err := ExportMaterials(matxTestGLB(t, dir), MaterialExportOptions{Targets: matxDigestTargets(), OutDir: out}); err != nil {
		t.Fatal(err)
	}
	files := matxReadTree(t, out)
	const want = "0ae4e76ec664dd566c9f97a80b7510fb135f0625c5043059898a0e7ba1d35fdf"
	if got := matxTreeDigest(files); got != want {
		t.Errorf("export without roles changed: digest %s, want %s (%d files)", got, want, len(files))
	}
}
