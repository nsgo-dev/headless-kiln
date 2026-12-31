package clibakemaps

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/bedrock"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepagoda"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type ExportResult struct {
	clicore.JSONResult
	Scene          string                 `json:"scene"`
	Anim           string                 `json:"anim,omitempty"`
	Anims          []string               `json:"anims,omitempty"`
	Format         string                 `json:"format"`
	File           string                 `json:"file,omitempty"`
	Sidecars       []string               `json:"sidecars,omitempty"`
	Only           []string               `json:"only,omitempty"`
	Bytes          int                    `json:"bytes,omitempty"`
	Triangles      int                    `json:"triangles,omitempty"`
	Animations     int                    `json:"animations,omitempty"`
	AnimationNames []string               `json:"animationNames,omitempty"`
	FPS            int                    `json:"fps,omitempty"`
	Textures       *climesh.TextureReport `json:"textures,omitempty"`
	// DeformOnly reports the bones -deform-only stripped.
	DeformOnly *animconstraints.DeformOnlyReport `json:"deformOnly,omitempty"`
	// Quantize reports the accessors -quantize rewrote.
	Quantize *scenecore2.QuantizeReport `json:"quantize,omitempty"`
	// QuantizeAnim reports the animation outputs -quantize-anim rewrote.
	QuantizeAnim *scenecore2.AnimQuantizeReport `json:"quantizeAnim,omitempty"`
	// Meshopt reports the buffer views -meshopt or -meshopt-khr compressed.
	Meshopt *scenecore2.MeshoptReport `json:"meshopt,omitempty"`
	// Cameras names the cutscene cameras -cameras wrote.
	Cameras []string `json:"cameras,omitempty"`
	// Sequence is what -sequence wrote.
	Sequence *exportSequenceReport `json:"sequence,omitempty"`
	// Import is what -import-sidecar found and wrote.
	Import *ImportSettingsReport `json:"import,omitempty"`
	// Alembic is what an .abc output sampled.
	Alembic *authorbuild.AlembicExportReport `json:"alembic,omitempty"`
	// Map is what a .map output wrote.
	Map *scenepagoda.MapExportReport `json:"map,omitempty"`
	// Bedrock is what a .geo.json output wrote.
	Bedrock *bedrock.Report `json:"bedrock,omitempty"`
}

type exportAnimSpec struct {
	Name string `json:"-" yaml:"-" xml:"-"`
	File string
}

// animListFlag collects repeatable (and/or comma-separated) -anim [name=]file.cutscene.yaml values.
type AnimListFlag struct {
	Items []exportAnimSpec `json:"-" yaml:"-" xml:"-"`
}

func (a *AnimListFlag) String() string {
	var parts []string
	for _, it := range a.Items {
		if it.Name != "" {
			parts = append(parts, it.Name+"="+it.File)
		} else {
			parts = append(parts, it.File)
		}
	}
	return strings.Join(parts, ",")
}

func (a *AnimListFlag) Set(val string) error {
	for _, raw := range strings.Split(val, ",") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		var spec exportAnimSpec
		if eq := strings.IndexByte(tok, '='); eq >= 0 {
			spec.Name = strings.TrimSpace(tok[:eq])
			spec.File = strings.TrimSpace(tok[eq+1:])
			if spec.Name == "" || spec.File == "" {
				return fmt.Errorf("invalid -anim %q: want [name=]file.cutscene.yaml", tok)
			}
		} else {
			spec.File = tok
		}
		a.Items = append(a.Items, spec)
	}
	if len(a.Items) == 0 {
		return fmt.Errorf("-anim %q names no cutscene file", val)
	}
	return nil
}

func CutsceneClipBase(path string) string {
	b := filepath.Base(path)
	for _, ext := range []string{".yaml", ".yml"} {
		if s, ok := strings.CutSuffix(b, ext); ok {
			b = s
			break
		}
	}
	if s := strings.TrimSuffix(b, ".cutscene"); s != "" {
		b = s
	}
	return b
}

// exportFormatExts lists the extensions export writes, the mesh formats, .abc, .map and .geo.json.
const ExportFormatExts = ".glb, .obj, .stl, .ply, .3mf, .step, .fbx, .dae, .usda, .usdc, .usdz, .abc, .map or .geo.json"

// meshDropDiagnostics is an export-attribute-dropped warning for each thing scene.MeshFormatDrops says a format output of b leaves out, usdMaterial being the material mode of a USD one.
func MeshDropDiagnostics(b *scenemodel.Built, format, usdMaterial, file string) []diag.Diagnostic {
	fix := MeshDropFix(format)
	var ds []diag.Diagnostic
	for _, dr := range sceneexportmesh.MeshFormatDrops(b, format, usdMaterial) {
		ds = append(ds, diag.Diagnostic{
			Severity: MeshDropSeverity(dr),
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Object:   dr.Object,
			Message:  fmt.Sprintf("%s: the %s output drops %s", dr.Object, format, dr.What),
			Fix:      fix,
		})
	}
	return ds
}

// MeshDropSeverity is warning, or info for what a format has no place for by design.
func MeshDropSeverity(dr sceneexportmesh.MeshDrop) string {
	if dr.Info {
		return diag.Info
	}
	return diag.Warning
}

// ModelDrops is the export-attribute-dropped warnings for what a format output, any but .glb, leaves out of the models of sc's objects, those onlyIDs names when it names any: material variants, unless variants says the output has them, and nodes KHR_node_visibility hides, which only a .glb can hold for a game to show later.
func ModelDrops(sc *sceneclothedit1.Scene, format, file string, onlyIDs []string, variants bool) []diag.Diagnostic {
	if sc == nil || sc.Doc == nil || sc.Built == nil {
		return nil
	}
	var ds []diag.Diagnostic
	add := func(object, what, fix string) {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Object:   object,
			Message:  fmt.Sprintf("%s: the %s output drops %s", object, format, what),
			Fix:      fix,
		})
	}
	variantsFix := "write .glb to keep the variants"
	if IsUSD(format) {
		variantsFix = "write them as a USD variant set with kiln export -usd-variants, or write .glb"
	}
	seen := map[string]bool{}
	var walk func(objs []sceneformat.ObjectDoc)
	walk = func(objs []sceneformat.ObjectDoc) {
		for i := range objs {
			o := &objs[i]
			walk(o.Children)
			if o.Model == "" || seen[o.Model] || !scenecore5.WithinObjects(sc.Built, o.ID, onlyIDs) {
				continue
			}
			seen[o.Model] = true
			doc, err := sc.Assets.Model(o.Model)
			if err != nil {
				continue
			}
			if len(doc.Variants) > 0 && !variants {
				names := make([]string, len(doc.Variants))
				for vi, v := range doc.Variants {
					names[vi] = v.Name
				}
				add(o.ID, "the material variants "+strings.Join(names, ", ")+" and writes the model's own materials", variantsFix)
			}
			if hidden := HiddenMeshNodes(doc); len(hidden) > 0 {
				add(o.ID, "the hidden nodes "+strings.Join(hidden, ", "), "write .glb to keep them for the game to show")
			}
		}
	}
	for _, l := range sc.Doc.Layers {
		walk(l.Objects)
	}
	return ds
}

// HiddenNodes names the mesh nodes the models of sc hide (HiddenMeshNodes).
func HiddenNodes(sc *sceneclothedit1.Scene) []string {
	var names []string
	var walk func(objs []sceneformat.ObjectDoc)
	walk = func(objs []sceneformat.ObjectDoc) {
		for i := range objs {
			if objs[i].Model != "" {
				if doc, err := sc.Assets.Model(objs[i].Model); err == nil {
					names = append(names, HiddenMeshNodes(doc)...)
				}
			}
			walk(objs[i].Children)
		}
	}
	if sc.Doc != nil {
		for _, l := range sc.Doc.Layers {
			walk(l.Objects)
		}
	}
	return names
}

// HiddenDropped is the model-dropped-content warning that writer, a command that makes a mesh of its own of what file's models show, leaves out the nodes they hide. It is empty when they hide none.
func HiddenDropped(sc *sceneclothedit1.Scene, file, writer string) []diag.Diagnostic {
	hidden := HiddenNodes(sc)
	if len(hidden) == 0 {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeModelDroppedContent,
		Stage:    diag.StageExport,
		File:     file,
		Message:  writer + " works on what is drawn and drops the hidden nodes " + strings.Join(hidden, ", "),
		Fix:      "show the nodes first, or remove them if the model does not need them",
	}}
}

// HiddenMeshNodes names the nodes of doc with a mesh that KHR_node_visibility hides, on themselves or a node above.
func HiddenMeshNodes(doc *gltf.Document) []string {
	var names []string
	for i := range doc.Nodes {
		if doc.Nodes[i].Mesh < 0 {
			continue
		}
		for n := i; n >= 0; n = doc.Nodes[n].Parent {
			if doc.Nodes[n].Hidden {
				names = append(names, doc.Nodes[i].Name)
				break
			}
		}
	}
	return names
}

// EventsDropped is the export-anim-dropped warning for the events of anims, which no format but .glb holds; fix says how to get them into the engine. It is empty when the clips have none.
func EventsDropped(anims []scenemodel.GLBAnimation, format, file, fix string) []diag.Diagnostic {
	n := 0
	var clips []string
	for _, a := range anims {
		if len(a.Events) > 0 {
			n += len(a.Events)
			clips = append(clips, a.Name)
		}
	}
	if n == 0 {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning,
		Code:     diag.CodeExportAnimDropped,
		Stage:    diag.StageExport,
		File:     file,
		Message:  fmt.Sprintf("the .%s output drops the clip events of %s (%d in all), which it has no place for", format, strings.Join(clips, ", "), n),
		Fix:      fix,
	}}
}

// EventsFix is the fix of EventsDropped for a command without -events-sidecar.
const EventsFix = "write the events in a file the engine reads with kiln clip events -engine, or write .glb to keep them"

// camerasFix is the fix for the cutscene camera an .fbx or USD export drops without -cameras.
const CamerasFix = "pass -cameras to write the cutscene's cameras as animated camera nodes with their lens"

// AnimDropped is the export-anim-dropped warning for what of clip the output leaves out.
func AnimDropped(file, object, clip, what string) diag.Diagnostic {
	msg := fmt.Sprintf("the clip %q drops %s", clip, what)
	if object != "" {
		msg = object + ": " + msg
	}
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeExportAnimDropped,
		Stage:    diag.StageExport,
		File:     file,
		Object:   object,
		Message:  msg,
		Fix:      "a glTF clip keys node translation, rotation and scale only: key the effect as a transform, bake it into the meshes, or render the cutscene with kiln frames to see it",
	}
}

// pointerDropped is the export-anim-dropped warning for each model clip whose KHR_animation_pointer channels the .glb leaves out. NSGo Game's exporter writes the pointers it is given as they are, against the exported file's indices, and reports no map from the model's materials, nodes and lights to the exported ones (https://github.com/nsgo-dev/nsgo-game/issues/4033), while the export renumbers and renames the materials, nodes and lights the model's channels point at, so Kiln does not pass them on.
func PointerDropped(sc *sceneclothedit1.Scene, file string, onlyIDs []string) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, id := range sc.PointerObjects() {
		if !scenecore5.WithinObjects(sc.Built, id, onlyIDs) {
			continue
		}
		counts := map[string]int{}
		var clips []string
		for _, ch := range sc.PointerChannels(id) {
			if counts[ch.Clip] == 0 {
				clips = append(clips, ch.Clip)
			}
			counts[ch.Clip]++
		}
		for _, clip := range clips {
			n := counts[clip]
			what := fmt.Sprintf("%d KHR_animation_pointer channel", n)
			if n != 1 {
				what += "s"
			}
			d := AnimDropped(file, id, clip, what+" of material, light or camera properties, which the .glb export does not carry over (nsgo-game#4033)")
			d.Fix = "key them again on the exported .glb with kiln matanim"
			ds = append(ds, d)
		}
	}
	return ds
}

// glbSkipDiagnostics turns what scenemodel.ExportGLB reports it skipped into export-attribute-dropped diagnostics: a warning for each object's mesh or material data, and one info per kind of scene object a .glb has no place for, such as lights, among the objects selected reports in.
func GlbSkipDiagnostics(file string, skipped []scenemodel.ExportSkipped, selected func(id string) bool) []diag.Diagnostic {
	var ds []diag.Diagnostic
	objects := map[string][]string{}
	var kinds []string
	for _, sk := range skipped {
		what := strings.ReplaceAll(sk.Kind, "_", " ")
		if climesh.MeshSceneObjectKinds[sk.Kind] {
			if !selected(sk.Target) {
				continue
			}
			if _, ok := objects[what]; !ok {
				kinds = append(kinds, what)
			}
			objects[what] = append(objects[what], sk.Target)
			continue
		}
		if sk.Detail != "" {
			what += " (" + sk.Detail + ")"
		}
		msg := "the .glb output drops " + what
		if sk.Target != "" {
			msg = sk.Target + ": " + msg
		}
		ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: file, Object: sk.Target, Message: msg, Fix: climesh.MeshSkipFix[sk.Kind]})
	}
	for _, kind := range kinds {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeExportAttributeDropped,
			Stage:    diag.StageExport,
			File:     file,
			Message:  fmt.Sprintf("the .glb output has no %s: %s", kind, strings.Join(objects[kind], ", ")),
			Fix:      "recreate them in the engine that loads the .glb",
		})
	}
	return ds
}
