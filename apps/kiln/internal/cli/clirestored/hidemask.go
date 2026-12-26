package clirestored

import (
	"encoding/json"
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var HidemaskCommand = &cliassemble2.Command{
	Name:    "hidemask",
	Args:    "<body.glb|.gltf|scene.yaml>",
	Summary: "Compute which body faces each outfit covers in every sampled pose and write them as a per-outfit bitmask vertex attribute (and optionally a COLOR_0 channel and a sidecar) that kiln mask -attr removes, so skin never pokes through clothes",
	Define:  defineHideMask,
}

type hidemaskResult struct {
	clicore.JSONResult
	Input     string `json:"input"`
	File      string `json:"file,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	Sidecar   string `json:"sidecar,omitempty"`
	Attribute string `json:"attribute,omitempty"`
	sceneclothproxy.HideMask
}

// hideMaskSidecar is the -sidecar document: per outfit, the hidden faces of each body part in the triangle order of its exported primitive, and the kiln mask call that removes them.
type hideMaskSidecar struct {
	Version     int      `json:"version"`
	Generator   string   `json:"generator"`
	Model       string   `json:"model"`
	Attribute   string   `json:"attribute"`
	Encoding    string   `json:"encoding"`
	VertexColor string   `json:"vertexColor,omitempty"`
	Mode        string   `json:"mode"`
	Poses       []string `json:"poses"`
	Offset      float64  `json:"offset"`
	Reach       float64  `json:"reach"`
	// MaskAll removes the skin under every outfit at once, for a body wearing them all.
	MaskAll string                  `json:"maskAll,omitempty"`
	Outfits []hideMaskSidecarOutfit `json:"outfits"`
}

type hideMaskSidecarOutfit struct {
	Name        string                `json:"name"`
	File        string                `json:"file"`
	Bit         int                   `json:"bit"`
	HiddenFaces int                   `json:"hiddenFaces"`
	MaskFaces   int                   `json:"maskFaces"`
	Mask        string                `json:"mask"`
	MaskColor   string                `json:"maskVertexColor,omitempty"`
	Parts       []hideMaskSidecarPart `json:"parts"`
}

type hideMaskSidecarPart struct {
	Node  string `json:"node"`
	Part  int    `json:"part"`
	Faces []int  `json:"faces"`
}

func defineHideMask(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outfitList, poses, mode, outAttr, vcolor, sidecar, out string
		offset, reach                                          float64
		samples                                                int
		asJSON                                                 bool
	)
	fs.StringVar(&outfitList, "outfit", "", "comma-separated outfit `models` sharing the body's skeleton by joint name, required; outfit N sets bit N")
	fs.Float64Var(&offset, "offset", 0.005, "least gap in `metres` between the body and the garment along the body normal for a point to count as covered")
	fs.Float64Var(&reach, "reach", 0.1, "farthest the garment may lie along the body normal, in `metres`, and still cover a point")
	fs.StringVar(&poses, "poses", "rest", "sampled `poses`: rest, all (rest and every clip of the body) or clip=<name>; a face stays unless covered in every one")
	fs.IntVar(&samples, "samples", 8, "`frames` sampled evenly across each clip, both ends included")
	fs.StringVar(&mode, "mode", "faces", "`test`: faces (corners and centroid along each face normal) or vertices (each vertex along its smoothed normal; a face is hidden when all three corners are)")
	fs.StringVar(&outAttr, "out-attr", sceneclothproxy.HideMaskAttribute, "underscore-prefixed vertex `attribute` for the bitmask, a FLOAT holding bit N where every face around the vertex is hidden under outfit N")
	fs.StringVar(&vcolor, "vcolor-channel", "", "also write the single outfit's bit as 1 or 0 into this COLOR_0 `channel`: r, g, b or a")
	fs.StringVar(&sidecar, "sidecar", "", "write the hidden face indices per outfit and part, and the kiln mask call for each, to this `.json` file")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-hidemask.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("hidemask takes one body file, got %d arguments", len(args))
		}
		if strings.TrimSpace(outfitList) == "" {
			return clicore.Usagef("hidemask needs -outfit <garment.glb>[,<garment.glb>...]")
		}
		outfitPaths, err := climesh.ParseListFlag("-outfit", outfitList)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		spec := sceneclothproxy.HideMaskSpec{Offset: offset, Reach: reach, Samples: samples, Mode: mode, Poses: poses}
		if c, ok := strings.CutPrefix(poses, "clip="); ok {
			spec.Poses, spec.Clip = "clip", c
		}
		if err := sceneclothproxy.ValidateHideMaskSpec(spec); err != nil {
			return clicore.Usagef("hidemask: %s", strings.NewReplacer("offset", "-offset", "reach", "-reach", "samples", "-samples", "mode", "-mode", "poses", "-poses").Replace(err.Error()))
		}
		if len(outfitPaths) > sceneclothproxy.HideMaskMaxOutfits {
			return clicore.Usagef("-outfit lists %d outfits; a bitmask holds at most %d", len(outfitPaths), sceneclothproxy.HideMaskMaxOutfits)
		}
		if vcolor != "" {
			if len(vcolor) != 1 || !strings.Contains("rgba", strings.ToLower(vcolor)) {
				return clicore.Usagef("-vcolor-channel must be r, g, b or a, got %q", vcolor)
			}
			if len(outfitPaths) != 1 {
				return clicore.Usagef("-vcolor-channel holds one outfit, got %d", len(outfitPaths))
			}
			vcolor = strings.ToLower(vcolor)
		}
		if !strings.HasPrefix(outAttr, "_") || len(outAttr) < 2 {
			return clicore.Usagef("-out-attr %q must start with an underscore and name something", outAttr)
		}
		if sidecar != "" && !strings.EqualFold(filepath.Ext(sidecar), ".json") {
			return clicore.Usagef("-sidecar %q must end with .json", sidecar)
		}
		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-hidemask.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := hidemaskResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "hidemask"}, Input: inPath}
		body, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && body == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || body == nil || body.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var outfits []*scenemodel.Built
		var names []string
		for _, p := range outfitPaths {
			o, ods, err := climesh.LoadMeshInput(p)
			if err != nil && o == nil {
				return fmt.Errorf("-outfit %s: %w", p, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, ods...)
			if diag.HasErrors(ods) || o == nil || o.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			outfits = append(outfits, o.Built)
			n := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
			if !clicore.IsMeshModel(p) {
				n = clicore.SceneBase(p)
			}
			names = append(names, n)
		}

		// The clips are read before the export, as kiln mask does, so the masked body keeps them.
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(body.Built, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		hm, err := sceneclothproxy.ComputeHideMask(body.Built, outfits, names, spec)
		doc.HideMask = hm
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		data, _, err := sceneclothproxy.ExportHideMaskGLB(body.Built, anims, hm, outAttr, vcolor)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.File, doc.Bytes, doc.Attribute = out, len(data), outAttr

		if sidecar != "" {
			// The mask calls name the model relative to the sidecar, so they run from the sidecar's directory.
			model := out
			if rel, err := filepath.Rel(filepath.Dir(sidecar), out); err == nil {
				model = rel
			}
			sc := hideMaskSidecarFor(model, outfitPaths, hm, outAttr, vcolor)
			buf, err := json.MarshalIndent(sc, "", "  ")
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := mediaexr.WriteFile(sidecar, append(buf, '\n')); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Sidecar = sidecar
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %d poses, %d faces)\n", out, hm.Mode, len(hm.Poses), hm.Faces)
			for _, o := range hm.Outfits {
				fmt.Fprintf(a.Stdout, "  bit %d %s: %d faces hidden, kiln mask -attr %s -bit %d -invert removes %d\n", o.Bit, o.Name, o.HiddenFaces, outAttr, o.Bit, o.MaskFaces)
				if len(o.UnmatchedJoints) > 0 {
					fmt.Fprintf(a.Stdout, "  bit %d %s: joints the body lacks stay at rest: %s\n", o.Bit, o.Name, strings.Join(o.UnmatchedJoints, ", "))
				}
			}
			if doc.Sidecar != "" {
				fmt.Fprintln(a.Stdout, doc.Sidecar)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func hideMaskSidecarFor(model string, outfitPaths []string, hm sceneclothproxy.HideMask, attr, vcolor string) hideMaskSidecar {
	sc := hideMaskSidecar{
		Version: 1, Generator: "kiln hidemask", Model: filepath.Base(model), Attribute: attr,
		Encoding:    "FLOAT SCALAR holding an integer bitmask: bit N is set on a vertex when every face around it is hidden under outfit N, so removing each face with a flagged corner never removes a visible face",
		VertexColor: vcolor,
		Mode:        hm.Mode, Poses: hm.Poses, Offset: hm.Offset, Reach: hm.Reach,
	}
	stem := strings.TrimSuffix(model, filepath.Ext(model))
	if len(hm.Outfits) > 1 {
		bits := make([]string, len(hm.Outfits))
		for k, o := range hm.Outfits {
			bits[k] = fmt.Sprint(o.Bit)
		}
		sc.MaskAll = fmt.Sprintf("kiln mask %s -attr %s -bit %s -invert -o %s-dressed.glb", model, attr, strings.Join(bits, ","), stem)
	}
	for k, o := range hm.Outfits {
		so := hideMaskSidecarOutfit{
			Name: o.Name, File: filepath.Base(outfitPaths[k]), Bit: o.Bit, HiddenFaces: o.HiddenFaces, MaskFaces: o.MaskFaces,
			Mask: fmt.Sprintf("kiln mask %s -attr %s -bit %d -invert -o %s-%s.glb", model, attr, o.Bit, stem, o.Name),
		}
		if vcolor != "" {
			so.MaskColor = fmt.Sprintf("kiln mask %s -vgroup color:%s -threshold 0.5 -invert -o %s-%s.glb", model, vcolor, stem, o.Name)
		}
		for _, p := range hm.Parts {
			faces := p.Hidden[k]
			if faces == nil {
				faces = []int{}
			}
			so.Parts = append(so.Parts, hideMaskSidecarPart{Node: p.Node, Part: p.Part, Faces: faces})
		}
		sc.Outfits = append(sc.Outfits, so)
	}
	return sc
}
