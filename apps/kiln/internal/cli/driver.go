package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var driverCommand = &command{
	name:    "driver",
	args:    "<input.glb>",
	summary: "Bake Blender-style drivers and RBF pose drivers into a .glb clip: drive morph weights or node channels from expressions over other channels or from target poses of joints",
	define:  driverDefine,
}

type driverResult struct {
	result
	*animconstraints.DriverReport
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
		rbf    string
		rbfOut string
		ue     string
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
	fs.StringVar(&rbf, "rbf", "", "YAML or JSON `file` of RBF pose drivers, evaluated before the drivers each frame: {rbf: [{name, sources: [joint], distance: quaternion|swing|twist, twistAxis: auto|x|y|z, radius (degrees, 0 is the mean pose distance), normalize, regularization, outputs: [<node>/<channel>], poses: [{name, clip, time, rotations: {joint: [x, y, z] degrees}, quaternions: {joint: [x, y, z, w]}, values: [one per output]}]}]}; -export stores them in the first source's extras.kiln_rbf")
	fs.StringVar(&rbfOut, "rbf-json", "", "write the RBF drivers' solver data (poses, Gaussian kernel coefficients and Unreal Pose Driver settings) to this JSON `file`")
	fs.StringVar(&ue, "unreal", "", "write an Unreal Editor Python `file` that makes a PoseAsset of each RBF driver's poses clip, which this also adds to the output")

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
		if !bake && !export && ue == "" && rbfOut == "" {
			return usagef("-bake=false needs -export, -export-json, -rbf-json or -unreal")
		}
		if ue != "" && !strings.EqualFold(filepath.Ext(ue), ".py") {
			return usagef("-unreal %q must end with .py", ue)
		}
		var drivers []animrootmotion.Driver
		if file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return usagef("-drivers: %v", err)
			}
			fromFile, err := animrootmotion.ParseDriverYAML(data)
			if err != nil {
				return usagef("%s: %v", file, err)
			}
			drivers = fromFile
		}
		for _, r := range rules {
			d, err := animrootmotion.ParseDriverRule(r)
			if err != nil {
				return usagef("-driver: %v", err)
			}
			drivers = append(drivers, d)
		}

		var rbfs []animconstraints.RBFDriver
		if rbf != "" {
			data, err := os.ReadFile(rbf)
			if err != nil {
				return usagef("-rbf: %v", err)
			}
			if rbfs, err = animconstraints.ParseRBFYAML(data); err != nil {
				return usagef("%s: %v", rbf, err)
			}
		}
		if (rbfOut != "" || ue != "") && len(rbfs) == 0 && (file != "" || len(rules) > 0) {
			return usagef("-rbf-json and -unreal need -rbf, or neither -drivers nor -driver so the stored RBF drivers are read")
		}

		doc := driverResult{result: result{Version: jsonVersion, Command: "driver"}}
		opts := animconstraints.DriverOptions{Clip: clip, FPS: fps, Drivers: drivers, RBF: rbfs, Export: export, NoBake: !bake, PoseClips: ue != ""}
		if len(drivers) == 0 && len(rbfs) == 0 && (rbfOut != "" || ue != "") {
			glb, err := os.ReadFile(in)
			if err != nil {
				return usagef("%v", err)
			}
			stored, err := animconstraints.ReadRBF(glb)
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			if len(stored) == 0 {
				return usagef("-rbf-json and -unreal need -rbf or RBF drivers stored in %s", in)
			}
			storedDrivers, err := animrootmotion.ReadDrivers(glb)
			if err != nil {
				doc.Error = err.Error()
				return a.finish(asJSON, &doc, &doc.result)
			}
			opts.RBF, opts.Drivers = stored, storedDrivers
		}
		rep, err := animconstraints.ApplyDriversFile(in, out, opts)
		if err == nil && side != "" {
			var data []byte
			if data, err = json.MarshalIndent(rep.Exported, "", "  "); err == nil {
				err = os.WriteFile(side, append(data, '\n'), 0o644)
			}
		}
		if err == nil && (rbfOut != "" || ue != "") {
			var solvers animconstraints.RBFExport
			if solvers, err = rbfSolverData(in, opts.RBF, rep.RBFExported); err == nil && rbfOut != "" {
				var data []byte
				if data, err = json.MarshalIndent(solvers, "", "  "); err == nil {
					err = mediaexr.WriteFile(rbfOut, append(data, '\n'))
				}
			}
			if err == nil && ue != "" {
				err = mediaexr.WriteFile(ue, animconstraints.RBFUnrealScript(solvers))
			}
		}
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.DriverReport = &rep
		if !asJSON {
			if bake {
				fmt.Fprintf(a.stdout, "driver: clip=%q drivers=%d rbf=%d frames=%d duration=%.3fs\n", rep.Clip, len(rep.Outputs), len(rep.RBF), rep.Frames, rep.Duration)
				for _, r := range rep.RBF {
					fmt.Fprintf(a.stdout, "  rbf %s: %d poses, radius %.4g deg, target error %.2g\n", r.Name, r.Poses, r.Radius, r.TargetError)
					for _, o := range r.Outputs {
						fmt.Fprintf(a.stdout, "    %s/%s: %.4g..%.4g\n", o.Node, o.Channel, o.Min, o.Max)
					}
				}
				for _, o := range rep.Outputs {
					fmt.Fprintf(a.stdout, "  %s/%s: %.4g..%.4g\n", o.Node, o.Channel, o.Min, o.Max)
				}
			}
			if rep.RBFExported != nil {
				fmt.Fprintf(a.stdout, "exported %d RBF driver(s) to extras.%s\n", len(rep.RBFExported.Solvers), animconstraints.RBFExtrasKey)
			}
			for _, c := range rep.PoseClips {
				fmt.Fprintf(a.stdout, "added poses clip %s\n", c)
			}
			for _, f := range []string{rbfOut, ue} {
				if f != "" {
					fmt.Fprintf(a.stdout, "wrote %s\n", f)
				}
			}
			if rep.Exported != nil {
				fmt.Fprintf(a.stdout, "exported %d driver(s) to extras.%s\n", len(rep.Exported.Drivers), animrootmotion.DriverExtrasKey)
				if side != "" {
					fmt.Fprintf(a.stdout, "wrote %s\n", side)
				}
			}
			fmt.Fprintf(a.stdout, "wrote %s\n", out)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// rbfSolverData is the solver data of the RBF drivers driver ran with: what -export stored, else rbfs resolved against the input.
func rbfSolverData(in string, rbfs []animconstraints.RBFDriver, exported *animconstraints.RBFExport) (animconstraints.RBFExport, error) {
	if exported != nil {
		return *exported, nil
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return animconstraints.RBFExport{}, err
	}
	return animconstraints.DescribeRBF(glb, rbfs)
}
