package climatops

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var DriverCommand = &cliassemble2.Command{
	Name:    "driver",
	Args:    "<input.glb>",
	Summary: "Bake Blender-style drivers and RBF pose drivers into a .glb clip: drive morph weights or node channels from expressions over other channels or from target poses of joints",
	Define:  driverDefine,
}

type driverResult struct {
	clicore.JSONResult
	*animconstraints.DriverReport
}

func driverDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		file   string
		rules  clispatial.ConstraintRuleFlags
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
	fs.StringVar(&clip, "clip", "", "animation `clip` name or 0-based index to sample and write (the only clip when omitted; required when the model has several)")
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
			return clicore.Usagef("driver takes one .glb file, got %d argument(s)", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("driver input %q must be a .glb file", in)
		}
		if out == "" || !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("driver requires -o <output.glb>")
		}
		if fps < 0 || fps > 240 {
			return clicore.Usagef("-fps must be between 0 and 240, got %d", fps)
		}
		if side != "" {
			export = true
		}
		if !bake && !export && ue == "" && rbfOut == "" {
			return clicore.Usagef("-bake=false needs -export, -export-json, -rbf-json or -unreal")
		}
		if ue != "" && !strings.EqualFold(filepath.Ext(ue), ".py") {
			return clicore.Usagef("-unreal %q must end with .py", ue)
		}
		var drivers []animrootmotion.Driver
		if file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				return clicore.Usagef("-drivers: %v", err)
			}
			fromFile, err := animrootmotion.ParseDriverYAML(data)
			if err != nil {
				return clicore.Usagef("%s: %v", file, err)
			}
			drivers = fromFile
		}
		for _, r := range rules {
			d, err := animrootmotion.ParseDriverRule(r)
			if err != nil {
				return clicore.Usagef("-driver: %v", err)
			}
			drivers = append(drivers, d)
		}

		var rbfs []animconstraints.RBFDriver
		if rbf != "" {
			data, err := os.ReadFile(rbf)
			if err != nil {
				return clicore.Usagef("-rbf: %v", err)
			}
			if rbfs, err = animconstraints.ParseRBFYAML(data); err != nil {
				return clicore.Usagef("%s: %v", rbf, err)
			}
		}
		if (rbfOut != "" || ue != "") && len(rbfs) == 0 && (file != "" || len(rules) > 0) {
			return clicore.Usagef("-rbf-json and -unreal need -rbf, or neither -drivers nor -driver so the stored RBF drivers are read")
		}

		doc := driverResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "driver"}}
		opts := animconstraints.DriverOptions{Clip: clip, FPS: fps, Drivers: drivers, RBF: rbfs, Export: export, NoBake: !bake, PoseClips: ue != ""}
		if len(drivers) == 0 && len(rbfs) == 0 && (rbfOut != "" || ue != "") {
			glb, err := os.ReadFile(in)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			stored, err := animconstraints.ReadRBF(glb)
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if len(stored) == 0 {
				return clicore.Usagef("-rbf-json and -unreal need -rbf or RBF drivers stored in %s", in)
			}
			storedDrivers, err := animrootmotion.ReadDrivers(glb)
			if err != nil {
				doc.Error = err.Error()
				return a.Finish(asJSON, &doc, &doc.JSONResult)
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
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		doc.DriverReport = &rep
		if !asJSON {
			if bake {
				fmt.Fprintf(a.Stdout, "driver: clip=%q drivers=%d rbf=%d frames=%d duration=%.3fs\n", rep.Clip, len(rep.Outputs), len(rep.RBF), rep.Frames, rep.Duration)
				for _, r := range rep.RBF {
					fmt.Fprintf(a.Stdout, "  rbf %s: %d poses, radius %.4g deg, target error %.2g\n", r.Name, r.Poses, r.Radius, r.TargetError)
					for _, o := range r.Outputs {
						fmt.Fprintf(a.Stdout, "    %s/%s: %.4g..%.4g\n", o.Node, o.Channel, o.Min, o.Max)
					}
				}
				for _, o := range rep.Outputs {
					fmt.Fprintf(a.Stdout, "  %s/%s: %.4g..%.4g\n", o.Node, o.Channel, o.Min, o.Max)
				}
			}
			if rep.RBFExported != nil {
				fmt.Fprintf(a.Stdout, "exported %d RBF driver(s) to extras.%s\n", len(rep.RBFExported.Solvers), animconstraints.RBFExtrasKey)
			}
			for _, c := range rep.PoseClips {
				fmt.Fprintf(a.Stdout, "added poses clip %s\n", c)
			}
			for _, f := range []string{rbfOut, ue} {
				if f != "" {
					fmt.Fprintf(a.Stdout, "wrote %s\n", f)
				}
			}
			if rep.Exported != nil {
				fmt.Fprintf(a.Stdout, "exported %d driver(s) to extras.%s\n", len(rep.Exported.Drivers), animrootmotion.DriverExtrasKey)
				if side != "" {
					fmt.Fprintf(a.Stdout, "wrote %s\n", side)
				}
			}
			fmt.Fprintf(a.Stdout, "wrote %s\n", out)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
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
