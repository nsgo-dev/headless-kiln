package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// loadProjectAssembly builds a *.assembly.yaml as kiln assemble writes its .glb, refusing one that breaks its palette lock and merging and naming its parts by material, so the projection paints over the same parts with the same baked normal, occlusion and ORM maps and procedural materials, except that no sculpt bakes the colour texture the projection replaces. The scene is nil when a diagnostic is an error.
func loadProjectAssembly(inPath string) (*sceneclothedit1.Scene, []diag.Diagnostic, string, error) {
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(inPath), ".yaml"), ".yml")
	stem = strings.TrimSuffix(stem, ".assembly")
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return nil, nil, stem, err
	}
	asmDoc, ds := sceneassembly.ParseAssemblyVars(inPath, raw, scenecore3.Vars{})
	if diag.HasErrors(ds) || asmDoc == nil {
		return nil, ds, stem, nil
	}
	// As kiln assemble does, a file whose colours break its palette lock is refused.
	lock, err := paletteLock(inPath)
	if err != nil {
		return nil, ds, stem, err
	}
	if len(lock) > 0 {
		return nil, append(ds, lock...), stem, nil
	}
	if asmDoc.Name == "" {
		asmDoc.Name = sanitizeFilePart(stem)
	}
	resolve := func(rel string) string {
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(filepath.Dir(inPath), filepath.FromSlash(rel))
	}
	mats := map[string]*sceneproctex.ProcTexResult{}
	loaded := make([]sceneassembly.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		var (
			sc     *sceneclothedit1.Scene
			pdiags []diag.Diagnostic
		)
		switch {
		case part.Sculpt != "":
			o := assemblySculptOptions(part)
			o.ColorTexture = "off"
			o.Vars = sculptPartVars(inPath, i, part, asmDoc.Seed)
			var b *sculptBuild
			if b, pdiags, err = loadAssemblySculpt(resolve(part.Sculpt), o); b != nil {
				sc = b.Scene
			}
			locateFields(inPath, raw, pdiags)
		case part.CAD != "":
			sc, _, pdiags, err = loadAssemblyCAD(resolve(part.CAD), partOverrides(inPath, raw, i, part))
			if err == nil && sc != nil && part.Material == "" {
				if err = unwrapCADUVs(sc); err != nil {
					err = fmt.Errorf("unwrap UVs: %w", err)
				}
			}
		default:
			src := resolve(part.Model)
			sc, pdiags, _, err = loadBakeInput(src)
			if err == nil && !diag.HasErrors(pdiags) && len(part.HideMaterials) > 0 {
				_, err = sceneprop.FilterModelMaterials(sc, src, part.HideMaterials)
			}
		}
		ds = append(ds, pdiags...)
		if err != nil {
			return nil, ds, stem, fmt.Errorf("part %q: %w", part.ID, err)
		}
		if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
			return nil, ds, stem, nil
		}
		if part.Material != "" {
			opts, tile, err := sceneassembly.AssemblyMaterialOptions(asmDoc, part.Material, func(rel string) (string, []byte, error) {
				p := resolve(rel)
				b, err := os.ReadFile(p)
				return p, b, err
			})
			if err != nil {
				return nil, ds, stem, fmt.Errorf("part %q: material %q: %w", part.ID, part.Material, err)
			}
			key := sceneassembly.AssemblyMaterialKey(asmDoc, part.Material)
			res := mats[key]
			if res == nil {
				if res, err = sceneterraingen.SynthesizeProcTex(opts); err != nil {
					return nil, ds, stem, fmt.Errorf("part %q: material %q: %w", part.ID, part.Material, err)
				}
				mats[key] = res
			}
			tile.AtlasSize, tile.Repeat = part.TexSize, true
			if err := scenemeshops.ApplyTiledProcTex(context.Background(), sc.Built, res, sanitizeFilePart(part.ID+"_"+part.Material), tile); err != nil {
				return nil, ds, stem, fmt.Errorf("part %q apply material: %w", part.ID, err)
			}
			sc.MaterialNames = map[uint32]string{}
			for _, d := range sc.Built.Drawables {
				for pi := range d.Parts {
					sc.MaterialNames[d.Parts[pi].MaterialID] = part.Material
				}
			}
		}
		loaded = append(loaded, sceneassembly.LoadedAssemblyPart{Spec: part, Scene: sc})
	}
	merged, _, rds, err := sceneface.MergeAssemblyParts(inPath, asmDoc.Name, loaded)
	locateFields(inPath, raw, rds)
	ds = append(ds, rds...)
	if err != nil {
		return nil, ds, stem, err
	}
	specs := make([]sceneassembly.AssemblyPart, len(loaded))
	for i, lp := range loaded {
		specs[i] = lp.Spec
	}
	sceneassembly.MergeAssemblyByMaterial(merged, specs)
	scenelod.NameMaterials(merged.Built, merged.MaterialNames)
	return merged, ds, stem, nil
}
