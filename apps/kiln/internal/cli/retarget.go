package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var retargetCommand = &command{
	name:    "retarget",
	args:    "-from <clips.glb|.gltf> -to <rig.glb> -o <out.glb>",
	summary: "Carry a humanoid model's animation clips onto another humanoid rig, as named glTF animations a cutscene's gltfClip plays",
	define:  defineRetarget,
}

type retargetResult struct {
	result
	From     string   `json:"from"`
	To       string   `json:"to"`
	Output   string   `json:"output,omitempty"`
	Replaced []string `json:"replaced,omitempty"`
	anim.RetargetReport
}

func defineRetarget(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		from, to, out    string
		mapFile, fromMap string
		clips            string
		fps              int
		asJSON           bool
	)
	fs.StringVar(&from, "from", "", "source model `file` (.glb or .gltf) whose animations to carry over")
	fs.StringVar(&to, "to", "", "target rigged model `file` (.glb)")
	fs.StringVar(&out, "o", "", "output `file` (.glb): the target with the retargeted clips added (default <target stem>.retargeted.glb)")
	fs.StringVar(&clips, "clip", "", "comma-separated source clip `names` (default every named clip)")
	fs.StringVar(&mapFile, "map", "auto", "target bone map: auto, or a boneMap YAML `file` mapping humanoid roles to the target's bones")
	fs.StringVar(&fromMap, "from-map", "auto", "source bone map: auto, or a boneMap YAML `file`")
	fs.IntVar(&fps, "fps", 30, "keyframes per `second` of the written clips")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 0 {
			return usagef("retarget takes no positional arguments, got %q", args)
		}
		if from == "" || to == "" {
			return usagef("retarget needs -from and -to")
		}
		if ext := strings.ToLower(filepath.Ext(from)); ext != ".glb" && ext != ".gltf" {
			return usagef("-from %q must end with .glb or .gltf", from)
		}
		if !strings.EqualFold(filepath.Ext(to), ".glb") {
			return usagef("-to %q must be a .glb, which retarget adds the clips to", to)
		}
		if out == "" {
			out = strings.TrimSuffix(to, filepath.Ext(to)) + ".retargeted.glb"
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		if fps < 1 || fps > 240 {
			return usagef("-fps must be 1 to 240, got %d", fps)
		}
		doc := retargetResult{result: result{Version: jsonVersion, Command: "retarget"}, From: from, To: to}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		src, err := gltf.LoadFS(os.DirFS(filepath.Dir(from)), filepath.Base(from))
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", from, err))
		}
		glb, err := os.ReadFile(to)
		if err != nil {
			return fail(err)
		}
		dst, err := gltf.Load(glb, nil)
		if err != nil {
			return fail(fmt.Errorf("load %s: %w", to, err))
		}
		opts := anim.RetargetOptions{FPS: fps}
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
			if m.file == "" || m.file == "auto" {
				continue
			}
			data, err := os.ReadFile(m.file)
			if err != nil {
				return fail(err)
			}
			bm, err := anim3d.DecodeBoneMap(data)
			if err != nil {
				if d, ok := diag.FromLoadErr(err, diag.StageParse); ok {
					d.File = m.file
					doc.Diagnostics = append(doc.Diagnostics, d)
					return a.finish(asJSON, &doc, &doc.result)
				}
				return fail(fmt.Errorf("%s: %w", m.file, err))
			}
			*m.dst = &bm
		}
		anims, rep, err := anim.Retarget(src, dst, opts)
		doc.RetargetReport = rep
		if err != nil {
			return fail(err)
		}
		for _, side := range []struct {
			roles       []string
			file, other string
		}{{rep.SourceOnly, from, "target"}, {rep.TargetOnly, to, "source"}} {
			for _, role := range side.roles {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRetargetUnmapped, Stage: diag.StageAnim, File: side.file, Field: "bones." + role,
					Message: fmt.Sprintf("humanoid role %s maps to a bone here but not on the %s model, so its motion is not carried over", role, side.other),
					Fix:     "name the bone in a boneMap file passed with -map or -from-map, or ignore it when the other rig has no such bone"})
			}
		}
		outBytes, replaced, err := scene.AppendGLBAnimations(glb, anims)
		if err != nil {
			return fail(err)
		}
		if err := media.WriteFile(out, outBytes); err != nil {
			return fail(err)
		}
		doc.Output, doc.Replaced = out, replaced
		if !asJSON {
			names := make([]string, len(rep.Clips))
			for i, c := range rep.Clips {
				names[i] = c.Name
			}
			fmt.Fprintf(a.stdout, "%s (%d bones, %d clips: %s)\n", out, len(rep.Bones), len(rep.Clips), strings.Join(names, ", "))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
