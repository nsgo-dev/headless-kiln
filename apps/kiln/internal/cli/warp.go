package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

var warpCommand = &command{
	name:    "warp",
	args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Blender-style Warp modifier: move vertices by the transform from a from point or node to a to point or node, with rotation, scale, falloff within a radius, strength and an optional vertex group, as a deformed mesh or per-frame morph targets for a clip",
	define:  defineWarp,
}

type warpResult struct {
	result
	Input string `json:"input"`
	Clip  string `json:"clip,omitempty"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	sceneclothproxy.WarpReport
}

func defineWarp(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		from, to   string
		rotate     string
		scale      string
		falloff    string
		radius     float64
		strength   float64
		mode       string
		group      string
		groupsPath string
		object     string
		clip       string
		fps        int
		out        string
		asJSON     bool
	)
	fs.StringVar(&from, "from", "", "from frame: a world point `x,y,z` or a node name whose world transform is used")
	fs.StringVar(&to, "to", "", "to frame: a world point `x,y,z` or a node name whose world transform is used")
	fs.StringVar(&rotate, "rotate", "", "turn the to frame by `x,y,z` XYZ Euler degrees")
	fs.StringVar(&scale, "scale", "", "scale the to frame by `x,y,z`")
	fs.StringVar(&falloff, "falloff", string(sceneclothproxy.HookFalloffNone), "falloff `shape` from the from origin to -radius: none, linear, smooth, sphere, root, inverse-square, sharp or constant")
	fs.Float64Var(&radius, "radius", 0, "falloff `distance` in world metres beyond which vertices stay put")
	fs.Float64Var(&strength, "strength", 1, "warp `factor`; negative warps by the inverse rotation and scale")
	fs.StringVar(&mode, "mode", string(sceneclothproxy.WarpOffset), "`blend` of partly weighted vertices: offset moves them straight toward the warped position, transform interpolates the transform (Blender's Preserve Volume)")
	fs.StringVar(&group, "group", "", "vertex `group` weighting the warp: joint:<name>, color:r|g|b|a or group:<name> (default every vertex)")
	fs.StringVar(&groupsPath, "groups", "", "modifier stack `file` (*.modifiers.yaml) whose vertexGroups group:<name> reads")
	fs.StringVar(&object, "object", "", "warp only the meshes under this `node`")
	fs.StringVar(&clip, "clip", "", "embedded glTF `clip` moving the from or to node: bake one morph target per frame into it")
	fs.IntVar(&fps, "fps", 30, "-clip sampling `rate` in frames per second, added to the clip's key times")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-warp.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("warp takes one model or scene file, got %d arguments", len(args))
		}
		spec := sceneclothproxy.WarpSpec{Falloff: sceneclothproxy.HookFalloff(falloff), Radius: radius, Strength: &strength, Mode: sceneclothproxy.WarpMode(mode)}
		for _, v := range []struct {
			name, raw string
			point     **[3]float64
			node      *string
		}{{"from", from, &spec.From, &spec.FromNode}, {"to", to, &spec.To, &spec.ToNode}} {
			raw := strings.TrimSpace(v.raw)
			if raw == "" {
				return usagef("warp needs -from and -to")
			}
			if !strings.Contains(raw, ",") {
				*v.node = raw
				continue
			}
			p, err := parseVec3CSV(raw)
			if err != nil {
				return usagef("-%s: %v", v.name, err)
			}
			*v.point = &p
		}
		for _, v := range []struct {
			name, raw string
			dst       **[3]float64
		}{{"rotate", rotate, &spec.Rotate}, {"scale", scale, &spec.Scale}} {
			if v.raw == "" {
				continue
			}
			p, err := parseVec3CSV(v.raw)
			if err != nil {
				return usagef("-%s: %v", v.name, err)
			}
			*v.dst = &p
		}
		if err := sceneclothproxy.ValidateWarpSpec(spec); err != nil {
			return usagef("%v", err)
		}
		fpsSet := false
		fs.Visit(func(f *flag.Flag) { fpsSet = fpsSet || f.Name == "fps" })
		if clip != "" {
			if spec.FromNode == "" && spec.ToNode == "" {
				return usagef("-clip needs -from or -to to name a node the clip moves")
			}
			if fps <= 0 {
				return usagef("-fps must be positive, got %d", fps)
			}
		} else if fpsSet {
			return usagef("-fps applies only to -clip")
		}
		var groups map[string]scenecore5.MaskSpec
		if groupsPath != "" {
			st, err := sceneclothproxy.LoadModifierStackFile(groupsPath)
			if err != nil {
				return fmt.Errorf("-groups %s: %w", groupsPath, err)
			}
			groups = st.VertexGroups
		}
		if group != "" {
			kind, name, ok := strings.Cut(strings.TrimSpace(group), ":")
			switch kind = strings.ToLower(strings.TrimSpace(kind)); {
			case !ok || strings.TrimSpace(name) == "" || (kind != "joint" && kind != "color" && kind != "group"):
				return usagef("-group %q must be joint:<name>, color:r|g|b|a or group:<name>", group)
			case kind == "group" && groupsPath == "":
				return usagef("-group %s needs -groups <file.modifiers.yaml>", group)
			case kind == "group":
				if _, found := groups[strings.TrimSpace(name)]; !found {
					return usagef("-groups %s has no vertex group %q", groupsPath, strings.TrimSpace(name))
				}
			}
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !isMeshModel(inPath) {
			stem = sceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", sanitizeFilePart(stem)+"-warp.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}

		doc := warpResult{result: result{Version: jsonVersion, Command: "warp"}, Input: inPath, Clip: clip}
		sc, ds, err := loadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		rep, err := sceneclothproxy.Warp(sc.Built, sceneclothproxy.WarpOptions{Warp: spec, Group: group, Groups: groups, Object: object, Clip: clip, FPS: fps})
		doc.WarpReport = rep
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		data, _, err := sceneexportglb.ExportGLB(sc.Built, rep.Animations)
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(data)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d/%d vertices moved, max %.4g m", out, rep.Moved, rep.Vertices, rep.MaxDisplacement)
			if clip != "" {
				fmt.Fprintf(a.stdout, ", %d frames, %d morph targets", rep.Frames, rep.Morphs)
			}
			fmt.Fprintf(a.stdout, ", %d bytes)\n", doc.Bytes)
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.stdout, "warning: %s\n", w)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
