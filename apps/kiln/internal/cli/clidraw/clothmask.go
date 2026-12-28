package clidraw

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var ClothmaskCommand = &cliassemble2.Command{
	Name:    "clothmask",
	Args:    "<garment" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Derive engine cloth masks (MaxDistance from anchor joints, backstop against a body) as vertex attributes, with a Unity and Unreal sidecar, for runtime cloth simulated on the garment's own mesh; for a dense garment use kiln clothproxy, which adds a low-poly simulation mesh with these masks",
	Define:  defineClothMask,
}

type clothmaskResult struct {
	clicore.JSONResult
	Input     string   `json:"input"`
	File      string   `json:"file,omitempty"`
	Bytes     int      `json:"bytes,omitempty"`
	Sidecar   string   `json:"sidecar,omitempty"`
	Script    string   `json:"script,omitempty"`
	Attribute string   `json:"attribute,omitempty"`
	Backstop  string   `json:"backstop,omitempty"`
	Engines   []string `json:"engines,omitempty"`
	sceneclothproxy.ClothMask
}

// clothMaskSidecar is the -sidecar document: the masks per part in each engine's terms, in the vertex order of the part's exported primitive.
type ClothMaskSidecar struct {
	Version        int               `json:"version"`
	Generator      string            `json:"generator"`
	Model          string            `json:"model"`
	Units          string            `json:"units"`
	AnchorJoints   []string          `json:"anchorJoints,omitempty"`
	MaxDistance    float64           `json:"maxDistance"`
	Falloff        string            `json:"falloff"`
	PinBelow       float64           `json:"pinBelow,omitempty"`
	BackstopOffset float64           `json:"backstopOffset,omitempty"`
	BackstopRadius float64           `json:"backstopRadius,omitempty"`
	Attributes     map[string]string `json:"attributes"`
	VertexColor    map[string]string `json:"vertexColor,omitempty"`
	Unity          *clothMaskUnity   `json:"unity,omitempty"`
	Unreal         *clothMaskUnreal  `json:"unreal,omitempty"`
}

type clothMaskUnity struct {
	Note     string               `json:"note"`
	Settings clothMaskUnityCloth  `json:"settings"`
	Meshes   []clothMaskUnityMesh `json:"meshes"`
}

// clothMaskUnityCloth are suggested starting values for a garment's UnityEngine.Cloth.
type clothMaskUnityCloth struct {
	StretchingStiffness    float64 `json:"stretchingStiffness"`
	BendingStiffness       float64 `json:"bendingStiffness"`
	Damping                float64 `json:"damping"`
	Friction               float64 `json:"friction"`
	UseGravity             bool    `json:"useGravity"`
	UseTethers             bool    `json:"useTethers"`
	WorldVelocityScale     float64 `json:"worldVelocityScale"`
	WorldAccelerationScale float64 `json:"worldAccelerationScale"`
	CollisionMassScale     float64 `json:"collisionMassScale"`
	ClothSolverFrequency   float64 `json:"clothSolverFrequency"`
}

type clothMaskUnityMesh struct {
	Node         string               `json:"node"`
	Part         int                  `json:"part"`
	Vertices     int                  `json:"vertices"`
	Coefficients []clothMaskUnityCoef `json:"coefficients"`
}

// clothMaskUnityCoef is one UnityEngine.ClothSkinningCoefficient.
type clothMaskUnityCoef struct {
	MaxDistance             float32  `json:"maxDistance"`
	CollisionSphereDistance *float32 `json:"collisionSphereDistance,omitempty"`
}

type clothMaskUnreal struct {
	Units      string                `json:"units"`
	Maps       []clothMaskUnrealMap  `json:"maps"`
	Meshes     []clothMaskUnrealMesh `json:"meshes"`
	Script     string                `json:"script"`
	Automated  []string              `json:"automated"`
	Manual     []string              `json:"manual"`
	Convention string                `json:"convention"`
}

type clothMaskUnrealMap struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Min         float32 `json:"min"`
	Max         float32 `json:"max"`
}

type clothMaskUnrealMesh struct {
	Node             string    `json:"node"`
	Part             int       `json:"part"`
	Vertices         int       `json:"vertices"`
	MaxDistance      []float32 `json:"maxDistance"`
	BackstopDistance []float32 `json:"backstopDistance,omitempty"`
	BackstopRadius   []float32 `json:"backstopRadius,omitempty"`
}

// clothMaskFalloffs are the curves -falloff takes, of kiln clothmask and of kiln clothproxy.
var clothMaskFalloffs = []string{string(scenevertex.VWeightLinear), string(scenevertex.VWeightSmooth)}

func defineClothMask(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		anchors, falloff, backstop, outAttr, engine, sidecar, pack, out string
		maxDist, offset, pinBelow                                       float64
		asJSON                                                          bool
	)
	fs.StringVar(&anchors, "anchor-joints", "", "comma-separated `joints` (such as Spine2,Hips) whose vertices are pinned: MaxDistance 0 where their summed skin weight reaches 0.5")
	fs.Float64Var(&maxDist, "max-dist", 0.15, "MaxDistance `metres` at the vertex farthest along the garment from the pinned region")
	fs.StringVar(&falloff, "falloff", "linear", "`curve` of the rise from the pinned region: linear or smooth")
	fs.StringVar(&backstop, "backstop", "", "body `model` (a closed mesh at rest) for the backstop channel and -pin-below")
	fs.Float64Var(&offset, "backstop-offset", 0.01, "`metres` the backstop keeps the cloth off the body")
	fs.Float64Var(&pinBelow, "pin-below", 0.02, "with -backstop, also pin vertices within `metres` of the body or inside it")
	fs.StringVar(&outAttr, "out-attr", sceneclothproxy.ClothMaxDistAttribute, "underscore-prefixed vertex `attribute` for the MaxDistance mask")
	fs.StringVar(&pack, "pack-vcolor", "", "also pack masks into COLOR_0 `channels`, such as r=maxdist,g=backstop, divided by -max-dist and clamped to [0, 1]")
	fs.StringVar(&engine, "engine", "both", "`engine` the -sidecar describes: unity, unreal or both")
	fs.StringVar(&sidecar, "sidecar", "", "write the per-engine mask description to this `.json` file (and, for Unreal, an editor script beside it)")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-clothmask.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("clothmask takes one garment file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		var joints []string
		for _, j := range strings.Split(anchors, ",") {
			if j = strings.TrimSpace(j); j != "" {
				joints = append(joints, j)
			}
		}
		if len(joints) == 0 && backstop == "" {
			return clicore.Usagef("clothmask needs -anchor-joints, -backstop or both to pin the garment")
		}
		if set["pin-below"] && backstop == "" {
			return clicore.Usagef("-pin-below measures to the -backstop body")
		}
		if set["backstop-offset"] && backstop == "" {
			return clicore.Usagef("-backstop-offset needs -backstop")
		}
		falloff = cmp.Or(strings.ToLower(strings.TrimSpace(falloff)), clothMaskFalloffs[0])
		if err := clikit.CheckValue("falloff", falloff, clothMaskFalloffs...); err != nil {
			return err
		}
		var engines []string
		switch engine {
		case "unity", "unreal":
			engines = []string{engine}
		case "both":
			engines = []string{"unity", "unreal"}
		default:
			return clicore.Usagef("-engine must be unity, unreal or both, got %q", engine)
		}
		if set["engine"] && sidecar == "" {
			return clicore.Usagef("-engine chooses what -sidecar describes; add -sidecar <file.json>")
		}
		if sidecar != "" && !strings.EqualFold(filepath.Ext(sidecar), ".json") {
			return clicore.Usagef("-sidecar %q must end with .json", sidecar)
		}
		var packs [4]string
		if pack != "" {
			p, err := sceneclothproxy.ParseClothMaskPack(pack)
			if err != nil {
				return clicore.Usagef("-pack-vcolor: %v", err)
			}
			if slices.Contains(p[:], "backstop") && backstop == "" {
				return clicore.Usagef("-pack-vcolor backstop needs -backstop")
			}
			packs = p
		}
		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-clothmask.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := clothmaskResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clothmask"}, Input: inPath}
		garment, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && garment == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || garment == nil || garment.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var body *scenemodel.Built
		if backstop != "" {
			bs, bds, err := climesh.LoadMeshInput(backstop)
			if err != nil && bs == nil {
				return fmt.Errorf("-backstop %s: %w", backstop, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, bds...)
			if diag.HasErrors(bds) || bs == nil || bs.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			body = bs.Built
		}
		spec := sceneclothproxy.ClothMaskSpec{AnchorJoints: joints, MaxDist: maxDist, Falloff: scenevertex.VWeightFalloff(falloff), BackstopOffset: offset}
		if body != nil {
			spec.PinBelow = pinBelow
		}
		cm, err := sceneclothproxy.ComputeClothMask(garment.Built, body, spec)
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.ClothMask = cm

		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(garment.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		data, _, err := sceneclothproxy.ExportClothMaskGLB(garment.Built, anims, cm, outAttr, packs)
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.File, doc.Bytes, doc.Attribute = out, len(data), outAttr
		if body != nil {
			doc.Backstop = sceneclothproxy.ClothBackstopAttribute
		}

		if sidecar != "" {
			sc := clothMaskSidecarFor(filepath.Base(out), cm, spec, outAttr, packs, engines)
			if sc.Unreal != nil {
				script := strings.TrimSuffix(sidecar, filepath.Ext(sidecar)) + ".unreal.py"
				sc.Unreal.Script = filepath.Base(script)
				py := fmt.Sprintf(clothMaskUnrealScript, filepath.Base(sidecar), filepath.Base(out))
				if err := mediaexr.WriteFile(script, []byte(py)); err != nil {
					return a.Fail(asJSON, &doc, &doc.JSONResult, err)
				}
				doc.Script = script
			}
			buf, err := json.MarshalIndent(sc, "", "  ")
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			if err := mediaexr.WriteFile(sidecar, append(buf, '\n')); err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			doc.Sidecar, doc.Engines = sidecar, engines
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d vertices, %d pinned, MaxDistance mean %.3f of %.3f m", out, cm.Vertices, cm.Pinned, cm.MeanMaxDist, cm.MaxDist)
			if body != nil {
				fmt.Fprintf(a.Stdout, ", backstop %.3f..%.3f m, %d inside the body", cm.MinBackstop, cm.MaxBackstop, cm.Inside)
			}
			fmt.Fprintln(a.Stdout, ")")
			if doc.Sidecar != "" {
				fmt.Fprintf(a.Stdout, "%s (%s)\n", doc.Sidecar, strings.Join(engines, ", "))
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func clothMaskSidecarFor(model string, cm sceneclothproxy.ClothMask, spec sceneclothproxy.ClothMaskSpec, outAttr string, packs [4]string, engines []string) ClothMaskSidecar {
	sc := ClothMaskSidecar{
		Version: 1, Generator: "kiln clothmask", Model: model, Units: "m",
		AnchorJoints: spec.AnchorJoints, MaxDistance: cm.MaxDist, Falloff: string(spec.Falloff),
		BackstopRadius: cm.BackstopRadius,
		Attributes:     map[string]string{"maxDistance": outAttr},
	}
	if sc.Falloff == "" {
		sc.Falloff = string(scenevertex.VWeightLinear)
	}
	hasBackstop := cm.BackstopRadius > 0
	if hasBackstop {
		sc.PinBelow, sc.BackstopOffset = spec.PinBelow, spec.BackstopOffset
		sc.Attributes["backstop"] = sceneclothproxy.ClothBackstopAttribute
	}
	for c, src := range packs {
		if src != "" {
			if sc.VertexColor == nil {
				sc.VertexColor = map[string]string{}
			}
			sc.VertexColor[string("rgba"[c])] = src
		}
	}
	if slices.Contains(engines, "unity") {
		u := &clothMaskUnity{
			Note: "coefficients follow the mesh's vertex order; where a Cloth has fewer vertices than its mesh, take each Cloth vertex's coefficient from the mesh vertex at the same position. maxDistance is in metres, 0 fixes the vertex to its skinned position.",
			Settings: clothMaskUnityCloth{
				StretchingStiffness: 1, BendingStiffness: 0.5, Damping: 0.1, Friction: 0.5, UseGravity: true, UseTethers: true,
				WorldVelocityScale: 0.5, WorldAccelerationScale: 1, CollisionMassScale: 0, ClothSolverFrequency: 120,
			},
		}
		for _, p := range cm.Parts {
			m := clothMaskUnityMesh{Node: p.Node, Part: p.Part, Vertices: p.Vertices, Coefficients: make([]clothMaskUnityCoef, p.Vertices)}
			for v := range p.Vertices {
				m.Coefficients[v].MaxDistance = p.MaxDist[v]
				if p.Backstop != nil {
					b := p.Backstop[v]
					m.Coefficients[v].CollisionSphereDistance = &b
				}
			}
			u.Meshes = append(u.Meshes, m)
		}
		sc.Unity = u
	}
	if slices.Contains(engines, "unreal") {
		const cm100 = 100
		r := &clothMaskUnreal{
			Units:      "cm",
			Convention: "BackstopDistance is how far a vertex may travel along its inward normal before meeting the backstop sphere, whose radius is BackstopRadius; the sphere sits that far behind the vertex, as Unity's collisionSphereDistance places it. Epic's Clothing Tool page does not state where the sphere's centre lies.",
			Automated: []string{
				"importing the model (AssetImportTask through AssetTools.import_asset_tasks)",
				"listing the imported skeletal mesh's clothing assets (SkeletalMesh.mesh_clothing_assets)",
			},
			Manual: []string{
				"creating the clothing data (Skeletal Mesh editor: Create Cloth Asset from Selection); Unreal Python exposes no call that creates or binds a clothing asset",
				"writing the MaxDistance, BackstopDistance and BackstopRadius weight maps; ClothingAssetCommon exposes only cloth_configs and physics_asset to Python, so paint them with the Clothing Tool from the values here",
			},
		}
		maxMap := clothMaskUnrealMap{Name: "MaxDistance", Description: "the maximum distance any point on the cloth can move from its animated position"}
		bdMap := clothMaskUnrealMap{Name: "BackstopDistance", Description: "the offset from any point on the cloth that limits movement within the Max Distance"}
		brMap := clothMaskUnrealMap{Name: "BackstopRadius", Description: "the sphere radius that, intersected with the Max Distance, keeps painted points out of that region"}
		first := true
		for _, p := range cm.Parts {
			m := clothMaskUnrealMesh{Node: p.Node, Part: p.Part, Vertices: p.Vertices, MaxDistance: make([]float32, p.Vertices)}
			if p.Backstop != nil {
				m.BackstopDistance = make([]float32, p.Vertices)
				m.BackstopRadius = make([]float32, p.Vertices)
			}
			for v := range p.Vertices {
				m.MaxDistance[v] = p.MaxDist[v] * cm100
				if p.Backstop != nil {
					m.BackstopDistance[v] = p.Backstop[v] * cm100
					m.BackstopRadius[v] = float32(cm.BackstopRadius) * cm100
				}
				if first {
					maxMap.Min, maxMap.Max = m.MaxDistance[v], m.MaxDistance[v]
					if p.Backstop != nil {
						bdMap.Min, bdMap.Max = m.BackstopDistance[v], m.BackstopDistance[v]
						brMap.Min, brMap.Max = m.BackstopRadius[v], m.BackstopRadius[v]
					}
					first = false
				}
				maxMap.Min, maxMap.Max = min(maxMap.Min, m.MaxDistance[v]), max(maxMap.Max, m.MaxDistance[v])
				if p.Backstop != nil {
					bdMap.Min, bdMap.Max = min(bdMap.Min, m.BackstopDistance[v]), max(bdMap.Max, m.BackstopDistance[v])
				}
			}
			r.Meshes = append(r.Meshes, m)
		}
		r.Maps = append(r.Maps, maxMap)
		if hasBackstop {
			r.Maps = append(r.Maps, bdMap, brMap)
		}
		sc.Unreal = r
	}
	return sc
}

// clothMaskUnrealScript is the Unreal editor script written beside the sidecar; %[1]s is the sidecar's file name, %[2]s the model's.
const clothMaskUnrealScript = `# Kiln clothmask: import the garment into Unreal and report its cloth masks.
# Run in the Unreal Editor (Tools > Execute Python Script) with this file beside %[1]s and %[2]s.
# Unreal Python exposes no call that creates a clothing asset or writes a cloth weight map (ClothingAssetCommon has only cloth_configs and physics_asset), so after import create the clothing data with Create Cloth Asset from Selection and paint the maps this prints, in cm.
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
DESTINATION = "/Game/Cloth"

with open(os.path.join(HERE, "%[1]s")) as f:
    masks = json.load(f)["unreal"]

task = unreal.AssetImportTask()
task.filename = os.path.join(HERE, "%[2]s")
task.destination_path = DESTINATION
task.automated = True
task.save = True
task.replace_existing = True
unreal.AssetToolsHelpers.get_asset_tools().import_asset_tasks([task])

for path in task.imported_object_paths:
    asset = unreal.EditorAssetLibrary.load_asset(path)
    if isinstance(asset, unreal.SkeletalMesh):
        clothing = asset.get_editor_property("mesh_clothing_assets")
        unreal.log("%%s: %%d clothing assets" %% (path, len(clothing)))

for mesh in masks["meshes"]:
    for name in ("maxDistance", "backstopDistance", "backstopRadius"):
        values = mesh.get(name)
        if values:
            unreal.log("%%s part %%d %%s: %%.2f to %%.2f cm over %%d vertices" %% (mesh["node"], mesh["part"], name, min(values), max(values), len(values)))
`
