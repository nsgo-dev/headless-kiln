package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/scenebodyshapes"
)

// propagateShapes runs kiln shape propagate: it carries the body's morph targets matching pats onto every outfit and writes each to oDir under its own name.
func (a *app) propagateShapes(doc *shapeResult, asJSON bool, body *scenemodel.Built, bodyPath string, outfits, pats []string, bindMax float64, oDir string) error {
	var names []string
	for _, s := range sceneface.ListMorphShapes(body) {
		if slices.Contains(names, s.Name) {
			continue
		}
		for _, pat := range pats {
			if ok, _ := path.Match(pat, s.Name); ok {
				names = append(names, s.Name)
				break
			}
		}
	}
	if len(names) == 0 {
		return usagef("-names %s matches none of the body's morph targets; add them with kiln mesh -add-shapes body", strings.Join(pats, ","))
	}
	rep := &shapePropagateReport{Names: names}
	doc.Propagate = rep
	offsets, err := bodyShapeOffsets(body, bodyPath)
	if err != nil && slices.ContainsFunc(names, func(n string) bool { return slices.Contains(scenebodyshapes.BodyShapeNames, n) }) {
		doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeShapeNoOffsets, Stage: diag.StageMesh, File: bodyPath,
			Message: fmt.Sprintf("no bone offsets for the body sliders: %v", err),
			Fix:     "propagate from the .glb kiln mesh -add-shapes body wrote, whose skeleton gives the offsets",
		})
	}
	written := map[string]string{}
	for _, in := range outfits {
		stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(in), filepath.Ext(in)))
		out := filepath.Join(oDir, stem+".glb")
		if prev, ok := written[out]; ok {
			return usagef("-to %s and %s would both be written to %s", prev, in, out)
		}
		written[out] = in
		for _, src := range []string{in, bodyPath} {
			if sameFile(src, out) {
				return usagef("-o-dir %s would overwrite %s; write the outfits elsewhere", oDir, src)
			}
		}
		sc, ds, err := loadMeshInput(in)
		if err != nil && sc == nil {
			return fmt.Errorf("-to %s: %w", in, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, doc, &doc.result)
		}
		pr, err := sceneclothproxy.PropagateMorphShapes(sc.Built, body, names, offsets, bindMax)
		if err != nil {
			return fmt.Errorf("-to %s: %w", in, err)
		}
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		sceneface.PadMorphWeightChannels(sc.Built, anims)
		data, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
		if err != nil {
			return fmt.Errorf("-to %s: %w", in, err)
		}
		if err := os.MkdirAll(oDir, 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		rep.Outfits = append(rep.Outfits, shapePropagatedOutfit{Input: in, File: out, Bytes: len(data), PropagateShapeReport: pr})
		if !asJSON {
			worst := pr.Rest
			for _, p := range pr.Penetration {
				if p.MaxPenetration > worst.MaxPenetration {
					worst = p
				}
			}
			at := "at rest"
			if worst.Name != "" {
				at = "at " + worst.Name + "=1"
			}
			fmt.Fprintf(a.stdout, "%s (%d shapes, bound %d/%d, max penetration %.4g m %s, %d bytes)\n", out, len(pr.Shapes), pr.BoundVertices, pr.Vertices, worst.MaxPenetration, at, len(data))
		}
	}
	return a.finish(asJSON, doc, &doc.result)
}

// sameFile reports whether a and b name the same file, by absolute path or, when both exist, by identity.
func sameFile(a, b string) bool {
	if fa, err := os.Stat(a); err == nil {
		if fb, err := os.Stat(b); err == nil {
			return os.SameFile(fa, fb)
		}
	}
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && aa == bb
}

// bodyShapeOffsets works out the bone offsets of the -add-shapes body length sliders from the humanoid skeleton of the body at path.
func bodyShapeOffsets(body *scenemodel.Built, path string) (map[string][]scenebodyshapes.BodyBoneOffset, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".glb" && ext != ".gltf" {
		return nil, fmt.Errorf("%s is not a .glb or .gltf file", filepath.Base(path))
	}
	gdoc, err := loadGLTFModel(path)
	if err != nil {
		return nil, err
	}
	bm, err := animcore.DetectRigBoneMap(gdoc)
	if err != nil {
		return nil, err
	}
	return scenebodyshapes.BodyShapeOffsets(body, bm.Bones)
}
