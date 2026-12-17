package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim"
)

var driverCommand = &command{
	name:    "driver",
	args:    "<input.glb>",
	summary: "Bake Blender-style drivers into a .glb clip: drive morph weights or node channels from expressions over other channels",
	define:  driverDefine,
}

type driverResult struct {
	result
	*anim.DriverReport
}

func driverDefine(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		file   string
		rules  constraintRuleFlags
		clip   string
		fps    int
		out    string
		asJSON bool
		export bool
		bake   bool
		side   string
	)
	fs.StringVar(&file, "drivers", "", "YAML or JSON `file` listing drivers (without it or -driver, the drivers the input stores in extras.kiln_drivers), evaluated in order each frame: {target: {node, channel, rotationMode}, type: scripted|average|sum|min|max, expression, variables: [{name, type: single_prop|transform|rotation_diff|distance, node, channel, nodes, space: world|local, rotationMode}]}; channels are loc_x..loc_z, rot_x..rot_z (radians), scale_x..scale_z and morph:<target>, and transform reads rot_w with rotationMode quaternion or swing and twist with swing_twist_x..z")
	fs.Var(&rules, "driver", "inline `driver` (repeatable, evaluated after the -drivers file), e.g. 'Body/morph:fix = clamp(bend / radians(90), 0, 1); bend = rotation_diff:UpperArm,Forearm'")
	fs.StringVar(&clip, "clip", "", "animation `clip` to sample and write (defaults to the first)")
	fs.IntVar(&fps, "fps", 0, "sample at this `rate` instead of the clip's key times (0 uses its key times)")
	fs.StringVar(&out, "o", "", "output `file` (.glb), required")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.BoolVar(&export, "export", false, "also store the drivers in each target node's extras.kiln_drivers for an engine to evaluate at runtime, replacing stored drivers of the same target and keeping the others")
	fs.BoolVar(&bake, "bake", true, "bake the drivers into the clip; -bake=false with -export only stores them, and needs no clip")
	fs.StringVar(&side, "export-json", "", "also write the exported drivers to this JSON sidecar `file` (implies -export)")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("driver takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return usagef("driver input %q must be a .glb file", in)
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("driver requires -o <output.glb>")
		}
		if fps < 0 || fps > 240 {
			return usagef("-fps must be between 0 and 240, got %d", fps)
		}
		if side != "" {
			export = true
		}
		if !bake && !export {
			return usagef("-bake=false needs -export or -export-json")
		}
		var drivers []anim.Driver
		if file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return usagef("-drivers: %v", err)
			}
			fromFile, err := anim.ParseDriverYAML(data)
			if err != nil {
				return usagef("%s: %v", file, err)
			}
			drivers = fromFile
		}
		for _, r := range rules {
			d, err := anim.ParseDriverRule(r)
			if err != nil {
				return usagef("-driver: %v", err)
			}
			drivers = append(drivers, d)
		}

		doc := driverResult{result: result{Version: jsonVersion, Command: "driver"}}
		rep, err := anim.ApplyDriversFile(in, out, anim.DriverOptions{Clip: clip, FPS: fps, Drivers: drivers, Export: export, NoBake: !bake})
		if err == nil && side != "" {
			var data []byte
			if data, err = json.MarshalIndent(rep.Exported, "", "  "); err == nil {
				err = os.WriteFile(side, append(data, '\n'), 0o644)
			}
		}
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.DriverReport = &rep
		if !asJSON {
			if bake {
				fmt.Fprintf(a.stdout, "driver: clip=%q drivers=%d frames=%d duration=%.3fs\n", rep.Clip, len(rep.Outputs), rep.Frames, rep.Duration)
				for _, o := range rep.Outputs {
					fmt.Fprintf(a.stdout, "  %s/%s: %.4g..%.4g\n", o.Node, o.Channel, o.Min, o.Max)
				}
			}
			if rep.Exported != nil {
				fmt.Fprintf(a.stdout, "exported %d driver(s) to extras.%s\n", len(rep.Exported.Drivers), anim.DriverExtrasKey)
				if side != "" {
					fmt.Fprintf(a.stdout, "wrote %s\n", side)
				}
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}
