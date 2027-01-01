package clitintmask

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

var RetargetCommand = &cliassemble2.Command{
	Name:    "retarget",
	Args:    "-from <clips.glb|.gltf|.fbx|.usda|.usdc|.usdz|.dae|.bvh> -to <rig.glb> -o <out.glb>",
	Summary: "Transfer motion, clip events and named morph targets from glTF or motion from BVH onto another rig, by humanoid role or a direct bone map",
	Define:  defineRetarget,
}

type RetargetResult struct {
	clicore.JSONResult
	From     string   `json:"from"`
	To       string   `json:"to"`
	Output   string   `json:"output,omitempty"`
	Replaced []string `json:"replaced,omitempty"`
	animcore.RetargetReport
}

func defineRetarget(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		from, to, out    string
		mapFile, fromMap string
		boneMapSpec      string
		clips            string
		fps              int
		noRootScale      bool
		ikSpec           string
		keepContacts     bool
		handTarget       string
		asJSON           bool
	)
	fs.StringVar(&from, "from", "", "source model `file` (.glb, .gltf, .fbx, .usda, .usdc, .usdz, .dae or .blend, such as a Mixamo download) whose animations to carry over, or a .bvh motion capture")
	fs.StringVar(&to, "to", "", "target rigged model `file` (.glb)")
	fs.StringVar(&out, "o", "", "output `file` (.glb): the target with the retargeted clips added (default <target stem>.retargeted.glb)")
	fs.StringVar(&clips, "clip", "", "comma-separated source clip `names` or 0-based indices (default every named clip); for a .bvh, the name its motion is written as (default the file's stem)")
	fs.StringVar(&mapFile, "map", "auto", "target bone map: auto, or a boneMap YAML `file` mapping the roles of a bone profile (humanoid, quadruped or custom, as kiln rig -map-out writes) to the target's bones; auto guesses the profile -from-map names, else the humanoid")
	fs.StringVar(&fromMap, "from-map", "auto", "source bone map: auto, or a boneMap YAML `file` of the profile -map names; auto guesses it for that profile, else the humanoid")
	fs.StringVar(&boneMapSpec, "bone-map", "", "direct source-to-target bone `map` for any skeleton, instead of humanoid roles: comma-separated src=dst pairs with base..tip=base..tip for chains of any length, or a YAML or JSON file of the same pairs, such as a kiln retargetmap -target -pair-map file")
	fs.BoolVar(&noRootScale, "no-root-scale", false, "move the root as far as the source's does instead of scaling its travel by the ratio of rest root heights")
	fs.IntVar(&fps, "fps", 30, "keyframes per `second` of the written clips")
	fs.StringVar(&ikSpec, "ik", "", "contact `passes` to run after retargeting with rigik's two-bone solver, comma-separated: feet pins each foot through the source's contacts to where the source foot stands, scaled by the hip scale; hands keeps the source's hand relationship given by -hand-target")
	fs.BoolVar(&keepContacts, "keep-contacts", false, "with -ik feet, write each foot contact's onset as a footstep_l or footstep_r clip event, unless the clip has one within 50 ms")
	fs.StringVar(&handTarget, "hand-target", "source-relative", "with -ik hands, the `target` the hands keep hold of: source-relative moves the left hand to where the source's left hand is in its right hand's space, prop=<joint> moves each hand not carrying the prop joint, which both models must have, to where the source's hand is in its space")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("retarget takes no positional arguments, got %q", args)
		}
		if from == "" || to == "" {
			return clicore.Usagef("retarget needs -from and -to")
		}
		ext := strings.ToLower(filepath.Ext(from))
		if ext != ".glb" && ext != ".gltf" && ext != ".fbx" && ext != ".bvh" && !climesh.IsUSD(from) && !climesh.IsCollada(from) && !climesh.IsBlend(from) {
			return clicore.Usagef("-from %q must end with .glb, .gltf, .fbx, .usda, .usdc, .usdz, .dae, .blend or .bvh", from)
		}
		if ext == ".bvh" && strings.Contains(clips, ",") {
			return clicore.Usagef("-clip names the one clip a .bvh is written as, got %q", clips)
		}
		if !strings.EqualFold(filepath.Ext(to), ".glb") {
			return clicore.Usagef("-to %q must be a .glb, which retarget adds the clips to", to)
		}
		if out == "" {
			out = strings.TrimSuffix(to, filepath.Ext(to)) + ".retargeted.glb"
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
		}
		if boneMapSpec != "" && (mapFile != "auto" || fromMap != "auto") {
			return clicore.Usagef("-bone-map replaces -map and -from-map")
		}
		var ik animcore.RetargetIK
		for p := range strings.SplitSeq(ikSpec, ",") {
			switch p = strings.TrimSpace(p); p {
			case "":
			case "feet":
				ik.Feet = true
			case "hands":
				ik.Hands = true
			default:
				return clicore.Usagef("-ik takes feet and hands, got %q", p)
			}
		}
		if keepContacts && !ik.Feet {
			return clicore.Usagef("-keep-contacts needs -ik feet")
		}
		ik.KeepContacts = keepContacts
		switch prop, isProp := strings.CutPrefix(handTarget, "prop="); {
		case handTarget == "source-relative":
		case isProp && strings.TrimSpace(prop) != "":
			ik.Prop = strings.TrimSpace(prop)
		default:
			return clicore.Usagef("-hand-target must be source-relative or prop=<joint>, got %q", handTarget)
		}
		if handTarget != "source-relative" && !ik.Hands {
			return clicore.Usagef("-hand-target needs -ik hands")
		}
		doc := RetargetResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "retarget"}, From: from, To: to}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		glb, err := os.ReadFile(to)
		if err != nil {
			return fail(err)
		}
		dst, err := modelfile.Load(glb, nil)
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", to, err))
		}
		opts := animcore.RetargetOptions{FPS: fps, NoRootScale: noRootScale, IK: ik}
		if boneMapSpec != "" {
			bm, err := loadRetargetBoneMap(boneMapSpec)
			if err != nil {
				return fail(err)
			}
			opts.BoneMap = &bm
		}
		if clips != "" {
			for c := range strings.SplitSeq(clips, ",") {
				if c = strings.TrimSpace(c); c != "" {
					opts.Clips = append(opts.Clips, c)
				}
			}
		}
		for _, m := range []struct {
			file string
			dst  **anim3d.BoneMap
		}{{mapFile, &opts.TargetMap}, {fromMap, &opts.SourceMap}} {
			bm, d, err := clispatial.LoadBoneMap(m.file)
			if d != nil {
				doc.Diagnostics = append(doc.Diagnostics, *d)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if err != nil {
				return fail(err)
			}
			*m.dst = bm
		}
		var anims []scenecore4.GLBNodeAnimation
		var rep animcore.RetargetReport
		if ext == ".bvh" {
			data, rerr := os.ReadFile(from)
			if rerr != nil {
				return fail(rerr)
			}
			b, perr := animbvh.ParseBVH(data)
			if perr != nil {
				return fail(fmt.Errorf("%s: %w", from, perr))
			}
			name := clips
			if name == "" {
				name = strings.TrimSuffix(filepath.Base(from), filepath.Ext(from))
			}
			anims, rep, err = animbvh.RetargetBVH(b, name, dst, opts)
		} else {
			src, lerr := climesh.LoadGLTFDocument(from)
			if lerr != nil {
				return fail(fmt.Errorf("load %s: %w", from, lerr))
			}
			anims, rep, err = animbvh.Retarget(src, dst, opts)
		}
		doc.RetargetReport = rep
		if err != nil {
			return fail(err)
		}
		for _, role := range rep.TargetOnly {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRetargetUnmapped, Stage: diag.StageAnim, File: to, Field: "bones." + role,
				Message: fmt.Sprintf("humanoid role %s maps to a bone here but not on the source model, so the bone keeps its rest pose", role),
				Fix:     "name the bone in a boneMap file passed with -from-map, or ignore it when the source rig has no such bone"})
		}
		if len(rep.Dropped) > 0 {
			doc.Diagnostics = append(doc.Diagnostics, droppedDiagnostic(from, rep.Dropped, opts.BoneMap != nil))
		}
		outBytes, replaced, err := scenecore6.AppendGLBAnimations(glb, anims)
		if err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		doc.Output, doc.Replaced = out, replaced
		if !asJSON {
			names := make([]string, len(rep.Clips))
			for i, c := range rep.Clips {
				names[i] = c.Name
			}
			fmt.Fprintf(a.Stdout, "%s (%d bones, %d clips: %s)\n", out, len(rep.Bones), len(rep.Clips), strings.Join(names, ", "))
			for _, c := range rep.Clips {
				if c.FeetIK != nil {
					fmt.Fprintf(a.Stdout, "  %s: %d foot contacts, max slide %.4g -> %.4g\n", c.Name, c.FeetIK.Contacts, c.FeetIK.MaxSlideBefore, c.FeetIK.MaxSlideAfter)
				}
				if c.HandsIK != nil {
					fmt.Fprintf(a.Stdout, "  %s: %s, max hand gap %.4g -> %.4g\n", c.Name, strings.Join(c.HandsIK.Hands, ", "), c.HandsIK.MaxGapBefore, c.HandsIK.MaxGapAfter)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// loadRetargetBoneMap reads -bone-map: inline pairs when it holds an =, a file otherwise.
func loadRetargetBoneMap(spec string) (animcore.RetargetBoneMap, error) {
	if strings.Contains(spec, "=") {
		return animcore.ParseRetargetBoneMap(spec)
	}
	data, err := os.ReadFile(spec)
	if err != nil {
		return animcore.RetargetBoneMap{}, err
	}
	m, err := animcore.DecodeRetargetBoneMap(data)
	if err != nil {
		return m, fmt.Errorf("%s: %w", spec, err)
	}
	return m, nil
}

// droppedDiagnostic warns that the source clips move bones whose motion the written clips leave out, listing them: those with no humanoid role first, then those whose role the target does not map, or under a direct bone map those it leaves out.
func droppedDiagnostic(from string, dropped []animcore.RetargetDropped, direct bool) diag.Diagnostic {
	if direct {
		names := make([]string, len(dropped))
		for i, d := range dropped {
			names[i] = d.Bone
		}
		return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRetargetDropped, Stage: diag.StageAnim, File: from,
			Message: fmt.Sprintf("the source clips move %d bones the -bone-map leaves out, whose motion is not carried over: %s", len(dropped), listNames(names, 12)),
			Fix:     "pair the bones with target bones in -bone-map, or ignore them when the target has no such bones"}
	}
	var noRole, noTarget []string
	for _, d := range dropped {
		if d.Role == "" {
			noRole = append(noRole, d.Bone)
		} else {
			noTarget = append(noTarget, d.Bone+" ("+d.Role+")")
		}
	}
	var parts []string
	if len(noRole) > 0 {
		parts = append(parts, fmt.Sprintf("%d with no humanoid role: %s", len(noRole), listNames(noRole, 12)))
	}
	if len(noTarget) > 0 {
		parts = append(parts, fmt.Sprintf("%d whose role the target model does not map: %s", len(noTarget), listNames(noTarget, 12)))
	}
	return diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRetargetDropped, Stage: diag.StageAnim, File: from,
		Message: fmt.Sprintf("the source clips move %d bones whose motion is not carried over, %s", len(dropped), strings.Join(parts, "; ")),
		Fix:     "map the bones' roles in a boneMap file passed with -from-map for the source or -map for the target; bones the humanoid profile has no role for, such as fingers, toes and shoulders, cannot be carried over"}
}

// listNames joins names, ending with a count of the rest after the first n.
func listNames(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:n], ", "), len(names)-n)
}
