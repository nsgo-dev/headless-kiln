package sceneprop

import (
	"fmt"
	"os"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FilterModelMaterials drops primitives from a loaded glTF/GLB model scene
// whose source glTF material name matches any entry in hidePatterns (case-insensitive
// substring match). Node hierarchies and skeleton joints are preserved intact.
func FilterModelMaterials(sc *sceneclothedit1.Scene, modelPath string, hidePatterns []string) (int, error) {
	if sc == nil || sc.Built == nil || len(hidePatterns) == 0 {
		return 0, nil
	}
	raw, err := os.ReadFile(modelPath)
	if err != nil {
		return 0, fmt.Errorf("hideMaterials read %s: %w", modelPath, err)
	}
	return FilterModelMaterialsBytes(sc, modelPath, raw, hidePatterns)
}

// FilterModelMaterialsBytes is FilterModelMaterials reading the glTF/GLB bytes from raw.
func FilterModelMaterialsBytes(sc *sceneclothedit1.Scene, modelPath string, raw []byte, hidePatterns []string) (int, error) {
	if sc == nil || sc.Built == nil || len(hidePatterns) == 0 {
		return 0, nil
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		return 0, fmt.Errorf("hideMaterials parse %s: %w", modelPath, err)
	}
	lowerPats := make([]string, 0, len(hidePatterns))
	for _, pat := range hidePatterns {
		if t := strings.ToLower(strings.TrimSpace(pat)); t != "" {
			lowerPats = append(lowerPats, t)
		}
	}
	if len(lowerPats) == 0 {
		return 0, nil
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

	hidden := 0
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
				hidden++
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
	return hidden, nil
}
