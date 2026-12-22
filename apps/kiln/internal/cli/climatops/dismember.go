package climatops

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/dismember"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var DismemberCommand = &cliassemble2.Command{
	Name:    "dismember",
	Args:    "<rigged.glb|.gltf|scene.yaml>",
	Summary: "Cut a skinned character into severable limb pieces at chosen joints: split the skin where each limb's weights take over, cap both sides with a domed stump in its own material, keep each piece on its own node skinned to the same skeleton with hidden caps, and write a manifest of the nodes to toggle, the limb's bones and suggested physics, plus optional standalone pieces re-rooted at the cut",
	Define:  defineDismember,
}

// DismemberResult is kiln dismember -json's document.
type DismemberResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	Manifest string   `json:"manifest,omitempty"`
	Pieces   []string `json:"pieces,omitempty"`
	Preview  string   `json:"preview,omitempty"`
	clicore.DeviceDoc
	// Triangles is the body's triangle count after the cut.
	Triangles int `json:"triangles"`
	// PhysicsSkipped says why the cuts have no physics, when no ragdoll could be fitted.
	PhysicsSkipped string          `json:"physicsSkipped,omitempty"`
	Cuts           []dismember.Cut `json:"cuts"`
}

func defineDismember(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		cuts, out, manifest, pieces string
		capMat, capColor            string
		preview, sever, focus       string
		device                      string
		dome, mass, spread          float64
		asJSON                      bool
	)
	size := clicore.Size{W: 640, H: 480}
	fs.StringVar(&cuts, "cuts", "", "comma-separated joint `names` to cut at, such as upperarm_l,forearm_r,thigh_l,neck, or auto for the neck, upper arms, forearms, thighs and shins of the rig's humanoid mapping")
	fs.StringVar(&out, "o", "", "output `.glb`: the body with each piece on a node of its own and the caps hidden (default out/<name>-dismember.glb)")
	fs.StringVar(&manifest, "manifest", "", "manifest `file` (.json) of the cuts, also written into the output's extras (default the output with .dismember.json)")
	fs.StringVar(&pieces, "pieces", "", "also write each severed limb as a standalone .glb in `dir`, re-rooted at its cut joint, for spawning as a physics prop")
	fs.Float64Var(&dome, "dome", dismember.DefaultDome, "cap dome `height` as a share of the cut's mean radius, in [-1, 1]; negative indents the caps")
	fs.StringVar(&capMat, "cap-material", dismember.DefaultCapMaterial, "material `name` of the stump caps")
	fs.StringVar(&capColor, "cap-color", "#e3988f", "flat base `colour` of the stump caps, #rrggbb")
	fs.Float64Var(&mass, "mass", collision.DefaultRagdollMass, "character `mass` in kg the suggested physics divides among the pieces")
	fs.StringVar(&preview, "preview", "", "also render the character with its limbs severed to PNG `file`, each piece pulled away from its stump")
	fs.StringVar(&sever, "sever", "", "-preview: comma-separated cut `joints` shown severed (default every cut)")
	fs.StringVar(&focus, "focus", "", "-preview: frame the stump of this cut `joint` up close")
	fs.Float64Var(&spread, "spread", 0.18, "-preview: how far severed pieces are pulled away, as a `share` of the character's height")
	fs.Var(&size, "size", "-preview size `N|WxH`")
	clicore.AddDeviceFlag(fs, &device)
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("dismember takes one input file, got %d arguments", len(args))
		}
		var opts dismember.Options
		switch strings.TrimSpace(cuts) {
		case "":
			return clicore.Usagef("dismember needs -cuts: joint names or auto")
		case "auto":
			opts.Auto = true
		default:
			names, err := climesh.ParseListFlag("-cuts", cuts)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			opts.Cuts = names
		}
		if math.IsNaN(dome) || dome < -1 || dome > 1 {
			return clicore.Usagef("-dome %v must be in [-1, 1]", dome)
		}
		if math.IsNaN(mass) || mass <= 0 {
			return clicore.Usagef("-mass %v must be positive", mass)
		}
		if strings.TrimSpace(capMat) == "" {
			return clicore.Usagef("-cap-material needs a name")
		}
		col, err := climesh.ParseNamedHexColor("-cap-color", capColor)
		if err != nil {
			return err
		}
		dev, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		var severed []string
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if preview == "" {
			for _, name := range []string{"sever", "focus", "spread", "size"} {
				if set[name] {
					return clicore.Usagef("-%s applies to -preview, which is not set", name)
				}
			}
		} else {
			if !strings.EqualFold(filepath.Ext(preview), ".png") {
				return clicore.Usagef("-preview %q must end with .png", preview)
			}
			if math.IsNaN(spread) || spread < 0 || spread > 2 {
				return clicore.Usagef("-spread %v must be in [0, 2]", spread)
			}
			if severed, err = climesh.ParseListFlag("-sever", sever); err != nil {
				return clicore.Usagef("%v", err)
			}
		}
		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-dismember.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if manifest == "" {
			manifest = strings.TrimSuffix(out, filepath.Ext(out)) + ".dismember.json"
		}
		if !strings.EqualFold(filepath.Ext(manifest), ".json") {
			return clicore.Usagef("-manifest %q must end with .json", manifest)
		}
		opts.Dome = dome
		opts.CapMaterial = strings.TrimSpace(capMat)
		opts.CapColor = [3]float64{float64(col.R) / 255, float64(col.G) / 255, float64(col.B) / 255}
		opts.File = inPath

		doc := DismemberResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "dismember"},
			Input:      inPath,
		}
		inScene, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && inScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || inScene == nil || inScene.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		b := inScene.Built

		// The clips animate the joints, which the cut leaves alone, so they are read now and written back.
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(b, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		if rag, err := clicore.FitRagdoll(inScene, mass); err != nil {
			doc.PhysicsSkipped = err.Error()
		} else {
			opts.Ragdoll = rag
		}

		res, err := dismember.Apply(b, opts)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.Diagnostics = append(doc.Diagnostics, res.Diagnostics...)
		doc.Triangles = res.Triangles
		if diag.HasErrors(res.Diagnostics) {
			doc.Cuts = res.Manifest.Cuts
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if pieces != "" {
			for i, c := range res.Manifest.Cuts {
				data, err := res.PieceGLB(c.Joint)
				if err != nil {
					doc.Error = err.Error()
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				path := filepath.Join(pieces, pieceFileName(c.Joint)+".glb")
				if err := writeOutput(path, data); err != nil {
					doc.Error = err.Error()
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				doc.Pieces = append(doc.Pieces, path)
				rel, err := filepath.Rel(filepath.Dir(manifest), path)
				if err != nil {
					rel = path
				}
				res.Manifest.Cuts[i].File = filepath.ToSlash(rel)
			}
		}

		data, _, err := sceneexportglb.ExportGLB(b, anims)
		if err == nil {
			data, err = dismember.Annotate(data, res)
		}
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err := writeOutput(out, data); err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.File, doc.Bytes = out, len(data)
		mj, err := json.MarshalIndent(res.Manifest, "", "  ")
		if err != nil {
			return err
		}
		if err := writeOutput(manifest, append(mj, '\n')); err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.Manifest = manifest
		doc.Cuts = res.Manifest.Cuts

		if preview != "" {
			img, info, err := dismember.Preview(b, res, dismember.PreviewOptions{W: size.W, H: size.H, Device: dev, Severed: severed, Focus: strings.TrimSpace(focus), Spread: spread})
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err := writePreview(preview, img); err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Preview = preview
			doc.DeviceDoc = clicore.DeviceDocOf(info)
		}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d cuts, body %d triangles; manifest %s)\n", out, len(res.Manifest.Cuts), res.Triangles, manifest)
			for _, c := range res.Manifest.Cuts {
				from := "body"
				if c.Parent != "" {
					from = c.Parent
				}
				fmt.Fprintf(a.Stdout, "  %s from %s: %d triangles, %d loops capped with %d triangles, %d bones", c.Joint, from, c.Triangles, c.Loops, c.CapTriangles, len(c.Bones))
				if c.Physics != nil {
					fmt.Fprintf(a.Stdout, ", %.3g kg", c.Physics.Mass)
				}
				if c.File != "" {
					fmt.Fprintf(a.Stdout, ", %s", c.File)
				}
				fmt.Fprintln(a.Stdout)
			}
			if doc.Preview != "" {
				fmt.Fprintf(a.Stdout, "preview %s\n", doc.Preview)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// pieceFileName is joint with every character outside letters, digits, dot, dash and underscore replaced by an underscore.
func pieceFileName(joint string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		}
		return '_'
	}, joint)
}

// writeOutput writes data to path, making its directory first.
func writeOutput(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, data)
}

func writePreview(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return climesh.WritePNGFile(path, img)
}
