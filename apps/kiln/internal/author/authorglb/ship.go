package authorglb

import (
	"bytes"
	"strings"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SetPartMaterialName names every material of sc, an assembly part that a procedural material textures, after that material, as kiln assemble writes it.
func SetPartMaterialName(sc *sceneclothedit1.Scene, material string) {
	sc.MaterialNames = map[uint32]string{}
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			sc.MaterialNames[d.Parts[pi].MaterialID] = material
		}
	}
}

// EncodeSculptGLB is the .glb kiln sculpt writes of a built sculpt: its materials named, through the full exporter when skins or PBR maps need it (scene.NeedsFullGLBExport), with the names of its connected solids for kiln rig, nil for none.
func EncodeSculptGLB(sc *sceneclothedit1.Scene, names *autorig.PartNames) ([]byte, error) {
	scenelod.NameMaterials(sc.Built, sc.MaterialNames)
	if sceneexportglb.NeedsFullGLBExport(sc.Built) {
		data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
		if err != nil {
			return nil, err
		}
		return sceneautorig.SetPartNames(data, names)
	}
	var buf bytes.Buffer
	if err := scenemodel.ExportGLB(sc.Built, &buf, scenemodel.ExportOptions{Flatten: true}); err != nil {
		return nil, err
	}
	return sceneautorig.SetPartNames(buf.Bytes(), names)
}

// EncodeAssemblyGLB is the .glb kiln assemble writes of a merged assembly, with the clips its file gives its parts.
func EncodeAssemblyGLB(sc *sceneclothedit1.Scene, clips []partnodes.Clip) ([]byte, error) {
	scenelod.NameMaterials(sc.Built, sc.MaterialNames)
	glb, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil || len(clips) == 0 {
		return glb, err
	}
	for _, c := range clips {
		for i := range c.Tracks {
			c.Tracks[i].Node = scenecore8.PartNodeName(c.Tracks[i].Node)
		}
	}
	return partnodes.Animate(glb, clips)
}

// shippedScene builds the sculpt or assembly file entryPath, whose contents are raw, as kiln sculpt or kiln assemble writes it, and loads back the .glb they write, so a budget measures what ships. It returns a nil scene with the build's diagnostics when one is an error.
func shippedScene(env *authorbuild.SourceEnv, kind authorbuild.Kind, entryPath string, raw []byte, vars scenecore3.Vars) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
		glb []byte
	)
	if kind == authorbuild.KindAssembly {
		sc, ds, err = loadAssemblyWithEnv(env, entryPath, raw, vars, authorbuild.QualityFull)
	} else {
		sc, ds, err = authorbuild.LoadSculptWithEnv(env, entryPath, raw, sceneassembly.AssemblyPart{}, vars, authorbuild.QualityFull)
	}
	if err != nil || diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, err
	}
	if kind == authorbuild.KindAssembly {
		var clips []partnodes.Clip
		if doc, _ := sceneassembly.ParseAssemblyVars(entryPath, raw, vars); doc != nil {
			clips, _ = doc.Clips()
		}
		glb, err = EncodeAssemblyGLB(sc, clips)
	} else {
		glb, err = EncodeSculptGLB(sc, nil)
	}
	if err != nil {
		return nil, ds, err
	}
	// The object takes the file's stem, as kiln check names the .glb it builds.
	id := shippedID(authorbuild.BaseOf(env, entryPath))
	base := id + ".glb"
	wrapper := "_kiln_shipped.scene.yaml"
	out, lds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(id, id, base), scenecore2.LoadOptions{
		FS:                fstest.MapFS{base: {Data: glb}},
		SkipAutoLightmaps: true,
		Context:           env.Ctx,
	})
	for _, d := range scenecore4.WrappedModelDiagnostics(wrapper, entryPath, lds) {
		ds = append(ds, d)
	}
	if err != nil || diag.HasErrors(ds) {
		return nil, ds, err
	}
	return out, ds, nil
}

// shippedBudgetScene is shippedScene for kiln check's budget, after the findings ds the check has so far: when the build fails, its errors ds lacks are added and the scene is nil.
func shippedBudgetScene(env *authorbuild.SourceEnv, kind authorbuild.Kind, entryPath string, vars scenecore3.Vars, ds []diag.Diagnostic) (*sceneclothedit1.Scene, []diag.Diagnostic, error) {
	raw, err := env.ReadFile(entryPath)
	if err != nil {
		return nil, ds, err
	}
	sc, bds, err := shippedScene(env, kind, entryPath, raw, vars)
	if err != nil || sc != nil {
		return sc, ds, err
	}
	have := make(map[string]bool, len(ds))
	for _, d := range ds {
		have[d.String()] = true
	}
	for _, d := range bds {
		if d.Severity == diag.Error && !have[d.String()] {
			ds = append(ds, d)
		}
	}
	return nil, ds, nil
}

// shippedID is the file name base without its .yaml and kind suffixes, with every character but letters, digits, '-', '_' and '.' replaced by '_', as kiln check names the .glb it builds of a model file.
func shippedID(base string) string {
	for _, ext := range []string{".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(base, ext); ok {
			base = s
			break
		}
	}
	for _, kind := range []string{".sculpt", ".assembly"} {
		if s, ok := strings.CutSuffix(base, kind); ok && s != "" {
			base = s
			break
		}
	}
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
