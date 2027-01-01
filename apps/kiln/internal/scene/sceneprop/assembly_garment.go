package sceneprop

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FilterModelMaterials drops primitives from a loaded glTF/GLB model scene
// whose source glTF material name matches any entry in hidePatterns (case-insensitive
// substring match), and returns the entries that match no material the model has.
// Node hierarchies and skeleton joints are preserved intact.
func FilterModelMaterials(sc *sceneclothedit1.Scene, modelPath string, hidePatterns []string) (*UnmatchedHide, error) {
	if sc == nil || sc.Built == nil || len(hidePatterns) == 0 {
		return nil, nil
	}
	return FilterModelMaterialsFrom(sc, modelPath, os.ReadFile, hidePatterns)
}

// UnmatchedHide is the hideMaterials entries of an assembly part that match none of its model's materials.
type UnmatchedHide struct {
	// Entries are the entries' indices in the list, and Materials the model's material names, in file order.
	Entries   []int
	Materials []string
}

// Diagnostics warns of each entry on its own place in the assembly file, where part is parts[index].
func (u *UnmatchedHide) Diagnostics(file string, raw []byte, index int, part, model string, hidePatterns []string) []diag.Diagnostic {
	if u == nil {
		return nil
	}
	ds := make([]diag.Diagnostic, 0, len(u.Entries))
	for _, i := range u.Entries {
		field := loaderr.Path("parts", index, "hideMaterials", i)
		line, col := loaderr.FindField(raw, field)
		has, fix := "none with a name", "drop the entry"
		if len(u.Materials) > 0 {
			has = strings.Join(u.Materials, ", ")
			fix = "name one of the model's materials, or a part of its name, or drop the entry"
		}
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeAssemblyHideUnmatched,
			Stage:    diag.StageScene,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Object:   part,
			Message:  fmt.Sprintf("part %q: hideMaterials entry %q matches no material of %s, so it hides nothing; its materials are %s", part, hidePatterns[i], model, has),
			Fix:      fix,
		})
	}
	return ds
}

// FilterModelMaterialsFrom is FilterModelMaterials reading the model, and the buffers a .gltf keeps in files beside it, with read.
func FilterModelMaterialsFrom(sc *sceneclothedit1.Scene, modelPath string, read func(path string) ([]byte, error), hidePatterns []string) (*UnmatchedHide, error) {
	if sc == nil || sc.Built == nil || len(hidePatterns) == 0 {
		return nil, nil
	}
	raw, err := read(modelPath)
	if err != nil {
		return nil, fmt.Errorf("hideMaterials read %s: %w", modelPath, err)
	}
	doc, err := modelfile.Load(raw, func(uri string) ([]byte, error) {
		if u, err := url.PathUnescape(uri); err == nil {
			uri = u
		}
		return read(filepath.Join(filepath.Dir(modelPath), filepath.FromSlash(uri)))
	})
	if err != nil {
		return nil, fmt.Errorf("hideMaterials parse %s: %w", modelPath, err)
	}
	unmatched := &UnmatchedHide{}
	for i := range doc.Materials {
		if n := doc.Materials[i].Name; n != "" && !slices.Contains(unmatched.Materials, n) {
			unmatched.Materials = append(unmatched.Materials, n)
		}
	}
	lowerPats := make([]string, 0, len(hidePatterns))
	for i, pat := range hidePatterns {
		t := strings.ToLower(strings.TrimSpace(pat))
		if t != "" {
			lowerPats = append(lowerPats, t)
		}
		if t == "" || !slices.ContainsFunc(unmatched.Materials, func(n string) bool { return strings.Contains(strings.ToLower(n), t) }) {
			unmatched.Entries = append(unmatched.Entries, i)
		}
	}
	if len(lowerPats) == 0 {
		return unmatched, nil
	}
	matchesHide := func(matName string) bool {
		lm := strings.ToLower(matName)
		for _, pat := range lowerPats {
			if strings.Contains(lm, pat) {
				return true
			}
		}
		return false
	}

	// Map glTF node name -> material name per triangle primitive (matching scenemodel.Build's primitive order).
	nodePrimMats := make(map[string][]string, len(doc.Nodes))
	for ni := range doc.Nodes {
		gn := &doc.Nodes[ni]
		if gn.Mesh < 0 || gn.Mesh >= len(doc.Meshes) {
			continue
		}
		mesh := &doc.Meshes[gn.Mesh]
		var mats []string
		for pi := range mesh.Primitives {
			pr := &mesh.Primitives[pi]
			switch pr.Mode {
			case gltf.ModePoints, gltf.ModeLines, gltf.ModeLineLoop, gltf.ModeLineStrip:
				continue
			}
			mName := ""
			if pr.Material >= 0 && pr.Material < len(doc.Materials) {
				mName = doc.Materials[pr.Material].Name
			}
			mats = append(mats, mName)
		}
		if gn.Name != "" {
			nodePrimMats[gn.Name] = mats
		}
		if mesh.Name != "" {
			if _, exists := nodePrimMats[mesh.Name]; !exists {
				nodePrimMats[mesh.Name] = mats
			}
		}
	}

	keptDrawables := make([]*scenemodel.Drawable, 0, len(sc.Built.Drawables))
	for _, d := range sc.Built.Drawables {
		if d == nil {
			continue
		}
		var matNames []string
		if d.Node != nil {
			matNames = nodePrimMats[d.Node.Name]
		}
		if len(matNames) != len(d.Parts) {
			keptDrawables = append(keptDrawables, d)
			continue
		}
		keptParts := make([]scenemodel.Part, 0, len(d.Parts))
		for pi := range d.Parts {
			if matchesHide(matNames[pi]) {
				continue
			}
			keptParts = append(keptParts, d.Parts[pi])
		}
		if len(keptParts) > 0 {
			d.Parts = keptParts
			keptDrawables = append(keptDrawables, d)
		}
	}
	sc.Built.Drawables = keptDrawables
	return unmatched, nil
}
