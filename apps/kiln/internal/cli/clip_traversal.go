package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenelighting"
)

func init() {
	obstacle := []string{"map", "duration", "obstacle-height", "obstacle-depth"}
	clipFlags[animbvh.GaitVault] = append(slices.Clone(obstacle), "from-navlink", "height-bucket")
	clipFlags[animbvh.GaitMantle] = append(slices.Clone(obstacle), "from-navlink", "height-bucket")
	clipFlags[animbvh.GaitLedgeHang] = slices.Clone(obstacle)
	clipFlags[animbvh.GaitShimmy] = append(slices.Clone(obstacle), "side", "distance")
	clipGenerated = append(clipGenerated, animbvh.TraversalKinds...)
}

// traversalFlags are the flags only the traversal clips take besides the obstacle's, which set GaitOptions directly.
type traversalFlags struct {
	fromNavlink string
	bucket      float64
}

func (f *traversalFlags) register(fs *flag.FlagSet, g *animcore.GaitOptions) {
	fs.Float64Var(&g.ObstacleHeight, "obstacle-height", 0, "vault, mantle, ledge_hang, shimmy: `metres` from the ground to the obstacle's top edge (default 1 leg length vaulting, 1.2 mantling, 2.3 hanging, or the least the hanging feet clear the ground at)")
	fs.Float64Var(&g.ObstacleDepth, "obstacle-depth", 0, "vault, mantle, ledge_hang, shimmy: `metres` the obstacle's top reaches along +Z from its near edge (default 0.4 leg lengths vaulting, 1 mantling, 0.5 hanging)")
	fs.StringVar(&f.fromNavlink, "from-navlink", "", "vault, mantle: a links `file` kiln navlink -o wrote; one clip for each -height-bucket its vault links (vault) or climb-up links (mantle) fall in, named by kind and height in centimetres (vault_100cm), instead of -obstacle-height")
	fs.Float64Var(&f.bucket, "height-bucket", 0.1, "vault, mantle -from-navlink: `metres` the links' heights are rounded to a multiple of, one clip per multiple")
}

// validate checks the traversal flags op was given.
func (f *traversalFlags) validate(fs *flag.FlagSet, op, name string) error {
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	for _, name := range []string{"obstacle-height", "obstacle-depth"} {
		if !set[name] {
			continue
		}
		if v := fs.Lookup(name).Value.(flag.Getter).Get().(float64); !(v > 0) || math.IsInf(v, 0) {
			return usagef("-%s must be positive and finite, got %g", name, v)
		}
	}
	if f.fromNavlink == "" {
		if set["height-bucket"] {
			return usagef("-height-bucket rounds the heights of -from-navlink's links, so it needs -from-navlink")
		}
		return nil
	}
	if set["obstacle-height"] {
		return usagef("clip %s -from-navlink takes each clip's height from its links, so it does not take -obstacle-height", op)
	}
	if name != "" {
		return usagef("clip %s -from-navlink names each clip by its height, so it does not take -name", op)
	}
	if !(f.bucket >= 0.01 && f.bucket <= 1) {
		return usagef("-height-bucket must be 0.01 to 1 metres, got %g", f.bucket)
	}
	if !strings.EqualFold(filepath.Ext(f.fromNavlink), ".json") {
		return usagef("-from-navlink %q must be the .json file kiln navlink -o writes", f.fromNavlink)
	}
	return nil
}

// traversalReport is one traversal clip generated from navigation links and the links it serves.
type traversalReport struct {
	Clip  string `json:"clip"`
	Links []int  `json:"links"`
	animcore.GaitReport
}

// linkHeight is how far the obstacle a link crosses stands above its floor: a vault's barrier above the higher of its floors, which navlink puts NavLinkVaultApexLift below the arc's apex, and a climb-up's rise.
func linkHeight(l scenelighting.NavLink) float64 {
	if l.Type == scenelighting.NavLinkVault {
		return l.ArcApex[1] - scenelighting.NavLinkVaultApexLift - max(l.Start[1], l.End[1])
	}
	return l.VerticalDelta
}

// run is clip vault and mantle -from-navlink: a clip for each height bucket of the links of the kind's type, added to the rig at out. A bucket the rig cannot traverse is left out with a warning naming its links.
func (f *traversalFlags) run(a *app, fs *flag.FlagSet, op, in, out, mapFile string, fps int, g animcore.GaitOptions, springs, springLoop string, asJSON bool) error {
	set := map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	if set["expressions"] {
		return usagef("clip %s -from-navlink does not take -expressions", op)
	}
	if !strings.EqualFold(filepath.Ext(in), ".glb") {
		return usagef("%q must be a .glb, which clip adds the clips to", in)
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".clips.glb"
	}
	if !strings.EqualFold(filepath.Ext(out), ".glb") {
		return usagef("-o %q must end with .glb", out)
	}
	doc := clipResult{result: result{Version: jsonVersion, Command: "clip"}, Op: op, Input: in}
	fail := func(err error) error {
		doc.Error = err.Error()
		return a.finish(asJSON, &doc, &doc.result)
	}
	data, err := os.ReadFile(f.fromNavlink)
	if err != nil {
		return fail(err)
	}
	var links scenelighting.NavLinkSet
	if err := json.Unmarshal(data, &links); err != nil {
		return fail(fmt.Errorf("%s: %w", f.fromNavlink, err))
	}
	want := scenelighting.NavLinkVault
	if op == animbvh.GaitMantle {
		want = scenelighting.NavLinkClimbUp
	}
	// Each bucket is a whole number of -height-bucket steps, so its clip's height and name are exact.
	buckets := map[int][]int{}
	for _, l := range links.Links {
		if l.Type != want {
			continue
		}
		if k := int(math.Round(linkHeight(l) / f.bucket)); k > 0 {
			buckets[k] = append(buckets[k], l.ID)
		}
	}
	if len(buckets) == 0 {
		return fail(fmt.Errorf("%s has no %s links for clip %s", f.fromNavlink, want, op))
	}
	bm, d, err := loadBoneMap(mapFile)
	if d != nil {
		doc.Diagnostics = append(doc.Diagnostics, *d)
		return a.finish(asJSON, &doc, &doc.result)
	}
	if err != nil {
		return fail(err)
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return fail(err)
	}
	model, err := gltf.Load(glb, nil)
	if err != nil {
		return fail(fmt.Errorf("load %s: %w", in, err))
	}
	g.Kind, g.Map, g.FPS, g.Cycles = op, bm, fps, 1
	var anims []scenecore4.GLBNodeAnimation
	var lines []string
	for _, k := range slices.Sorted(func(yield func(int) bool) {
		for k := range buckets {
			if !yield(k) {
				return
			}
		}
	}) {
		g.ObstacleHeight = float64(k) * f.bucket
		ids := buckets[k]
		an, rep, err := animbvh.Gait(model, g)
		if err != nil {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeAnimUnsupported, Stage: diag.StageAnim, File: f.fromNavlink,
				Message: fmt.Sprintf("no clip for links %s: %v", joinInts(ids), err), Fix: "traverse these links another way, or pass -map for a rig whose arms and legs reach them"})
			continue
		}
		an.Name = fmt.Sprintf("%s_%dcm", op, int(math.Round(g.ObstacleHeight*100)))
		if springs != animbvh.SpringsOff {
			// A traversal from a link is a one-shot, its springs settling from rest unless -spring-loop yes.
			var ds []diag.Diagnostic
			an, _, ds, err = bakeClipSprings(model, an, springLoop == "yes", bm, springs, in, false)
			if len(anims) == 0 {
				doc.Diagnostics = append(doc.Diagnostics, ds...)
			}
			if err != nil {
				return fail(err)
			}
		}
		anims = append(anims, an)
		doc.Traversals = append(doc.Traversals, traversalReport{Clip: an.Name, Links: ids, GaitReport: rep})
		lines = append(lines, fmt.Sprintf("%s: %d links, %.4g s%s", an.Name, len(ids), rep.Duration, traversalSummary(rep)))
	}
	if len(anims) == 0 {
		return fail(fmt.Errorf("the rig traverses none of the %s links in %s", want, f.fromNavlink))
	}
	outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, anims)
	if err != nil {
		return fail(err)
	}
	if err := mediaexr.WriteFile(out, outBytes); err != nil {
		return fail(err)
	}
	doc.Output, doc.Replaced = out, replaced
	if len(anims) == 1 {
		doc.Clip = anims[0].Name
	}
	if !asJSON {
		fmt.Fprintf(a.stdout, "%s (%s)\n", out, strings.Join(lines, "; "))
	}
	return a.finish(asJSON, &doc, &doc.result)
}

// traversalSummary describes a traversal's obstacle and motion for the text output.
func traversalSummary(rep animcore.GaitReport) string {
	s := fmt.Sprintf(", %.4g m obstacle %.4g m deep, %.4g m along", rep.ObstacleHeight, rep.ObstacleDepth, rep.Distance)
	if rep.Rise != 0 {
		s += fmt.Sprintf(", %.4g m up", rep.Rise)
	}
	if rep.Variant != "" {
		s += ", " + rep.Variant
	}
	return s + fmt.Sprintf(", hand error %.2g m", rep.HandError)
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, x := range v {
		s[i] = fmt.Sprint(x)
	}
	return strings.Join(s, ", ")
}
