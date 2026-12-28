package clidraw

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var ClothproxyCommand = &cliassemble2.Command{
	Name:    "clothproxy",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Build a low-resolution, evenly triangulated cloth simulation mesh for a garment, skinned and masked, with a sidecar binding every garment vertex to it, for Chaos Cloth, Unity Cloth and XPBD solvers; to mask the garment's own mesh use kiln clothmask",
	Define:  defineClothProxy,
}

// clothProxyDefaultBudget is the vertex budget when neither -edge nor -max-verts is set: a few hundred particles, the size real-time garment cloth runs at.
const clothProxyDefaultBudget = 400

type clothproxyResult struct {
	clicore.JSONResult
	Input   string `json:"input"`
	File    string `json:"file,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	Binding string `json:"binding,omitempty"`
	*sceneclothproxy.ClothProxy
}

// clothProxySidecar is the -binding document: how each garment vertex follows the proxy, and the proxy's masks.
type ClothProxySidecar struct {
	Version     int                     `json:"version"`
	Generator   string                  `json:"generator"`
	Model       string                  `json:"model"`
	Units       string                  `json:"units"`
	Garment     string                  `json:"garment"`
	Proxy       string                  `json:"proxy"`
	Vertices    int                     `json:"vertices"`
	Triangles   int                     `json:"triangles"`
	MeanEdge    float64                 `json:"meanEdge"`
	Masks       clothProxySidecarMasks  `json:"masks"`
	Reconstruct string                  `json:"reconstruct"`
	Parts       []clothProxySidecarPart `json:"parts"`
	Quality     clothProxyQuality       `json:"quality"`
	Engines     map[string][]string     `json:"engines"`
}

type clothProxySidecarMasks struct {
	AnchorJoints   []string          `json:"anchorJoints,omitempty"`
	MaxDistance    float64           `json:"maxDistance"`
	BackstopOffset float64           `json:"backstopOffset,omitempty"`
	BackstopRadius float64           `json:"backstopRadius,omitempty"`
	Pinned         int               `json:"pinned"`
	Attributes     map[string]string `json:"attributes"`
	VertexColor    map[string]string `json:"vertexColor"`
}

// clothProxySidecarPart binds the vertices of one garment primitive, in its vertex order: three proxy vertex indices, three barycentric weights and three offset components per vertex.
type clothProxySidecarPart struct {
	Node     string    `json:"node"`
	Part     int       `json:"part"`
	Material string    `json:"material,omitempty"`
	Vertices int       `json:"vertices"`
	Tri      []int32   `json:"tri"`
	Bary     []float32 `json:"bary"`
	Offset   []float32 `json:"offset"`
}

type clothProxyQuality struct {
	MaxDistance  float64 `json:"maxDistance"`
	MeanDistance float64 `json:"meanDistance"`
	Threshold    float64 `json:"threshold"`
	Outside      int     `json:"outside"`
}

func defineClothProxy(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		garment, anchors, falloff, backstop, out, binding string
		edge, maxDist, offset, pinBelow, bindWarn         float64
		budget                                            int
		asJSON                                            bool
	)
	fs.StringVar(&garment, "garment", "", "garment `name`: a mesh node (all its primitives) or a material (the primitives drawing with it); empty takes the model's only mesh")
	fs.Float64Var(&edge, "edge", 0, "target proxy edge length in `metres` (default: the longest edge -max-verts allows)")
	fs.IntVar(&budget, "max-verts", clothProxyDefaultBudget, "proxy vertex `budget`, which lengthens the edges until it holds; beside -edge it applies only when set")
	fs.StringVar(&anchors, "anchor-joints", "", "comma-separated `joints` (such as Spine2,Hips) whose proxy vertices are pinned: MaxDistance 0 where their summed skin weight reaches 0.5")
	fs.Float64Var(&maxDist, "max-dist", 0.15, "MaxDistance `metres` at the proxy vertex farthest along the garment from the pinned region")
	fs.StringVar(&falloff, "falloff", "linear", "`curve` of the rise from the pinned region: linear or smooth")
	fs.StringVar(&backstop, "backstop", "", "body `model` (a closed mesh at rest) for the backstop and -pin-below, or self for the model's other meshes")
	fs.Float64Var(&offset, "backstop-offset", 0.01, "`metres` the backstop keeps the cloth off the body")
	fs.Float64Var(&pinBelow, "pin-below", 0.02, "with -backstop, also pin proxy vertices within `metres` of the body or inside it")
	fs.Float64Var(&bindWarn, "bind-warn", 0.01, "garment vertices farther than `metres` from the proxy count as outside it")
	fs.StringVar(&out, "o", "", "output `.glb` file: the model with the proxy added (default out/<name>-clothproxy.glb)")
	fs.StringVar(&binding, "binding", "", "binding sidecar `.json` file (default beside -o, <name>.binding.json)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("clothproxy takes one model file, got %d arguments", len(args))
		}
		falloff = cmp.Or(strings.ToLower(strings.TrimSpace(falloff)), clothMaskFalloffs[0])
		if err := clikit.CheckValue("falloff", falloff, clothMaskFalloffs...); err != nil {
			return err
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
			return clicore.Usagef("clothproxy needs -anchor-joints, -backstop or both to pin the proxy")
		}
		for _, name := range []string{"pin-below", "backstop-offset"} {
			if set[name] && backstop == "" {
				return clicore.Usagef("-%s needs -backstop", name)
			}
		}
		if edge < 0 || math.IsNaN(edge) || math.IsInf(edge, 0) {
			return clicore.Usagef("-edge must be a positive length, got %v", edge)
		}
		if budget < 0 || (set["max-verts"] && budget < 4) {
			return clicore.Usagef("-max-verts must be at least 4, got %d", budget)
		}
		if edge > 0 && !set["max-verts"] {
			budget = 0
		}
		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-clothproxy.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if binding == "" {
			binding = strings.TrimSuffix(out, filepath.Ext(out)) + ".binding.json"
		}
		if !strings.EqualFold(filepath.Ext(binding), ".json") {
			return clicore.Usagef("-binding %q must end with .json", binding)
		}

		doc := clothproxyResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "clothproxy"}, Input: inPath}
		model, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && model == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || model == nil || model.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		spec := sceneclothproxy.ClothProxySpec{
			Garment: garment, EdgeLength: edge, MaxVertices: budget, BindWarn: bindWarn, BodySelf: backstop == "self",
			Mask: sceneclothproxy.ClothMaskSpec{AnchorJoints: joints, MaxDist: maxDist, Falloff: scenevertex.VWeightFalloff(falloff), BackstopOffset: offset},
		}
		if backstop != "" {
			spec.Mask.PinBelow = pinBelow
		}
		if backstop != "" && backstop != "self" {
			bs, bds, err := climesh.LoadMeshInput(backstop)
			if err != nil && bs == nil {
				return fmt.Errorf("-backstop %s: %w", backstop, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, bds...)
			if diag.HasErrors(bds) || bs == nil || bs.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			spec.Body = bs.Built
		}
		// Clips come from the model before the proxy joins it; the proxy shares the garment's skin, so they pose it too.
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(model.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		cp, err := sceneclothproxy.AddClothProxy(model.Built, spec)
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.ClothProxy = cp
		data, _, err := sceneexportglb.ExportGLB(model.Built, anims)
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.File, doc.Bytes = out, len(data)
		buf, err := json.MarshalIndent(clothProxySidecarFor(filepath.Base(out), cp, spec), "", "  ")
		if err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		if err := mediaexr.WriteFile(binding, append(buf, '\n')); err != nil {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		doc.Binding = binding
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s: %d vertices, %d triangles, edges %.3f m mean, CV %.2f; %d pinned)\n", out, cp.Name, cp.Vertices, cp.Triangles, cp.MeanEdge, cp.EdgeCV, cp.Mask.Pinned)
			fmt.Fprintf(a.Stdout, "%s (%d garment vertices, %.4f m mean and %.4f m max from the proxy, %d beyond %.3f m)\n", binding, cp.RenderVertices, cp.MeanBindDist, cp.MaxBindDist, cp.Outside, cp.BindWarn)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func clothProxySidecarFor(model string, cp *sceneclothproxy.ClothProxy, spec sceneclothproxy.ClothProxySpec) ClothProxySidecar {
	sc := ClothProxySidecar{
		Version: 1, Generator: "kiln clothproxy", Model: model, Units: "m",
		Garment: cp.Garment, Proxy: cp.Name, Vertices: cp.Vertices, Triangles: cp.Triangles, MeanEdge: cp.MeanEdge,
		Masks: clothProxySidecarMasks{
			AnchorJoints: spec.Mask.AnchorJoints, MaxDistance: cp.Mask.MaxDist, BackstopRadius: cp.Mask.BackstopRadius, Pinned: cp.Mask.Pinned,
			Attributes:  map[string]string{"maxDistance": sceneclothproxy.ClothMaxDistAttribute},
			VertexColor: map[string]string{"r": "maxDistance / masks.maxDistance", "b": "1 where pinned (maxDistance 0)"},
		},
		Reconstruct: "for each garment vertex, with x0, x1, x2 the proxy vertices tri names in their current positions: p = bary0*x0 + bary1*x1 + bary2*x2 + offset0*T + offset1*S + offset2*N, where T = normalize(x1 - x0), N = normalize((x1 - x0) x (x2 - x0)) and S = N x T; at rest this is the garment's rest position, and a rigid motion of the proxy moves it rigidly. Positions are the model's rest world space, metres.",
		Quality:     clothProxyQuality{MaxDistance: cp.MaxBindDist, MeanDistance: cp.MeanBindDist, Threshold: cp.BindWarn, Outside: cp.Outside},
		Engines: map[string][]string{
			"unreal": {
				"Import the model as a skeletal mesh; " + cp.Name + " imports as its own section. In the Skeletal Mesh editor, Create Clothing Data from Section on that section, then Apply Clothing Data to the garment's section: Chaos Cloth simulates the proxy and computes its own mesh-to-mesh skinning to the garment, so it does not read this binding. Then hide or remove the proxy section.",
				"Paint MaxDistance (and BackstopDistance and BackstopRadius) with the Clothing Tool from " + sceneclothproxy.ClothMaxDistAttribute + " and " + sceneclothproxy.ClothBackstopAttribute + ", times 100 for centimetres: Unreal Python exposes no call that writes a cloth weight map.",
			},
			"unity": {
				"UnityEngine.Cloth simulates the mesh of the SkinnedMeshRenderer it is on: add it to " + cp.Name + "'s renderer, set each coefficients[i].maxDistance from " + sceneclothproxy.ClothMaxDistAttribute + " (the proxy has no coincident vertices, so the Cloth has one coefficient per proxy vertex, in its order), and give it a material that draws nothing.",
				"Each LateUpdate, read Cloth.vertices and place the garment's vertices with this binding, writing them to the garment's mesh.",
			},
			"nsgo": {
				"Simulate the proxy as a cloth3d mesh cloth: set its mesh to the proxy's node path, its maxDistanceAttribute to " + sceneclothproxy.ClothMaxDistAttribute + " and its backstopAttribute to " + sceneclothproxy.ClothBackstopAttribute + ".x, the backstop distance. Or build it on physics3d.SoftWorld: AddParticle per proxy vertex (Pinned where maxDistance is 0), AddDistance per proxy edge and AddBending across each interior edge, then each frame move the pinned particles to their skinned positions and AddTether every free particle to a pinned one at its skinned position with maxDistance as the length.",
				"Place the garment's vertices from the particles with this binding.",
			},
		},
	}
	if cp.Mask.BackstopRadius > 0 {
		sc.Masks.BackstopOffset = spec.Mask.BackstopOffset
		sc.Masks.Attributes["backstop"] = sceneclothproxy.ClothBackstopAttribute
		sc.Masks.VertexColor["g"] = "backstop distance / masks.maxDistance"
	}
	for _, p := range cp.Parts {
		sp := clothProxySidecarPart{Node: p.Node, Part: p.Part, Material: p.Material, Vertices: p.Vertices,
			Tri: make([]int32, 0, 3*p.Vertices), Bary: make([]float32, 0, 3*p.Vertices), Offset: make([]float32, 0, 3*p.Vertices)}
		for _, b := range p.Binds {
			sp.Tri = append(sp.Tri, b.Tri[:]...)
			sp.Bary = append(sp.Bary, float32(b.Bary[0]), float32(b.Bary[1]), float32(b.Bary[2]))
			sp.Offset = append(sp.Offset, float32(b.Offset[0]), float32(b.Offset[1]), float32(b.Offset[2]))
		}
		sc.Parts = append(sc.Parts, sp)
	}
	return sc
}
