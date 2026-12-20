package cliuv

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/physprop"
)

var PhyspropCommand = &cliassemble2.Command{
	Name:    "physprop",
	Args:    "<model.glb>",
	Summary: "Compute each body's mass, centre of mass and inertia, author hinge, slider and fixed joints, float bodies on buoyancy pontoons and write them as KHR_physics_rigid_bodies with Unity, Unreal, Godot and NSGo Game files",
	Define:  definePhysprop,
}

type PhyspropResult struct {
	clicore.JSONResult
	*physprop.Report
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

// physpropJoints collects repeated -joint flags, parsed as they come.
type physpropJoints []physprop.JointSpec

func (j *physpropJoints) String() string { return fmt.Sprint(len(*j)) }

func (j *physpropJoints) Set(v string) error {
	spec, err := physprop.ParseJointFlag(v)
	if err != nil {
		return err
	}
	*j = append(*j, spec)
	return nil
}

func definePhysprop(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out        string
		density    float64
		massStr    string
		bodiesStr  string
		joints     physpropJoints
		jointsPath string
		engineStr  string
		outDir     string
		buoyancy   bool
		fluid      float64
		pontoons   int
		asJSON     bool
		unity      clikit.UnityPackage
	)
	fs.StringVar(&out, "o", "", "output `model.glb` (default out/<name>-physprop.glb), with <name>.physprop.json beside it")
	fs.Float64Var(&density, "density", physprop.DefaultDensity, "density in `kg/m³` of geometry whose material has no kiln surfacetype tag; tagged materials take their surface's density")
	fs.StringVar(&massStr, "mass", "", "`glob=kg` pairs separated by commas, such as 'Door=25,Lid*=4', that set the total mass of matching bodies, scaling their density")
	fs.StringVar(&bodiesStr, "bodies", "", "`globs` on node names, separated by commas, of the dynamic bodies (default: the jointed nodes when there are joints, else every top-most node that draws a mesh)")
	fs.Var(&joints, "joint", "repeatable joint `spec` type:node[,key=value...], node a glob, with type hinge, slider or fixed and keys to (the node it holds to; default the world), axis (auto finds a hinge on the node's bounding-box edge, else x,y,z in model space; default 0,1,0 for a hinge and 0,0,1 for a slider), pivot (x,y,z), limits (min,max in degrees or metres), motor (velocity,maxForce[,damping]), spring (stiffness,damping[,target]), break (force[,torque] in N and N*m, past which nsgo and unity break the joint) and name")
	fs.StringVar(&jointsPath, "joints", "", "YAML or JSON `file` with a joints list of mappings with the -joint keys plus type and node")
	fs.StringVar(&engineStr, "engine", "", "`engines`, separated by commas, to write <model>.physprop.<engine>.json for in their axes and units: unity (with an editor script adding Rigidbody and joint components), unreal (with a script adding mass overrides and PhysicsConstraint actors), godot (with a .tscn of RigidBody3D and joint nodes) or nsgo (an NSGo Game prefab <model>.physprop.scene.yaml of body3d, collider3d, joint3d and, with -buoyancy, trigger3d water, with its .physics.yaml materials, instead of a sidecar)")
	fs.StringVar(&outDir, "out-dir", "", "`directory` for the engine files (default: the output model's directory)")
	fs.BoolVar(&buoyancy, "buoyancy", false, "float each body upright in still water: its waterline, draft and freeboard, centre of buoyancy, metacentric heights for roll and pitch and buoyancy pontoons, added under it in the .glb and listed in the sidecars")
	fs.Float64Var(&fluid, "fluid-density", physprop.DefaultFluidDensity, "water density in `kg/m³` for -buoyancy: 1000 fresh, 1025 sea")
	fs.IntVar(&pontoons, "pontoons", 0, "buoyancy sample points per body for -buoyancy, at most 64 (default 0: 4 to 8 from the waterplane's length over width)")
	unity.Define(fs, "-engine unity: also pack the Unity sidecar and its editor script, in an Editor folder, into this .unitypackage `file`", "-unitypackage: project `folder` the assets go in (default Assets/Kiln/<output model name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("physprop takes one .glb file, got %d arguments", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("physprop reads a .glb file, got %q", in)
		}
		if math.IsNaN(density) || math.IsInf(density, 0) || density <= 0 {
			return clicore.Usagef("-density must be > 0, got %v", density)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if (set["fluid-density"] || set["pontoons"]) && !buoyancy {
			return clicore.Usagef("-fluid-density and -pontoons need -buoyancy")
		}
		if math.IsNaN(fluid) || math.IsInf(fluid, 0) || fluid <= 0 {
			return clicore.Usagef("-fluid-density must be > 0, got %v", fluid)
		}
		if pontoons < 0 || pontoons > physprop.MaxPontoons {
			return clicore.Usagef("-pontoons must be within 0 to %d, got %d", physprop.MaxPontoons, pontoons)
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+"-physprop.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		opts := physprop.Options{Density: density, OutDir: outDir, Joints: joints}
		if buoyancy {
			opts.Buoyancy = &physprop.BuoyancyOptions{FluidDensity: fluid, Pontoons: pontoons}
		}
		for part := range strings.SplitSeq(massStr, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			glob, kg, ok := strings.Cut(part, "=")
			m, err := strconv.ParseFloat(strings.TrimSpace(kg), 64)
			if !ok || err != nil || math.IsNaN(m) || math.IsInf(m, 0) || m <= 0 {
				return clicore.Usagef("-mass %q: want glob=kg with kg > 0", part)
			}
			if _, err := path.Match(strings.TrimSpace(glob), ""); err != nil {
				return clicore.Usagef("-mass %q: %v", part, err)
			}
			opts.Masses = append(opts.Masses, physprop.MassRule{Glob: strings.TrimSpace(glob), Mass: m})
		}
		for g := range strings.SplitSeq(bodiesStr, ",") {
			if g = strings.TrimSpace(g); g != "" {
				if _, err := path.Match(g, ""); err != nil {
					return clicore.Usagef("-bodies %q: %v", g, err)
				}
				opts.Bodies = append(opts.Bodies, g)
			}
		}
		if jointsPath != "" {
			data, err := os.ReadFile(jointsPath)
			if err != nil {
				return err
			}
			specs, err := physprop.ParseJointsFile(data)
			if err != nil {
				return clicore.Usagef("-joints %s: %v", jointsPath, err)
			}
			opts.Joints = append(opts.Joints, specs...)
		}
		for e := range strings.SplitSeq(engineStr, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e == "" || slices.Contains(opts.Engines, e) {
				continue
			}
			if !slices.Contains(physprop.Engines, e) {
				return clicore.Usagef("-engine must be among %s, got %q", strings.Join(physprop.Engines, ", "), e)
			}
			opts.Engines = append(opts.Engines, e)
		}
		if outDir != "" && len(opts.Engines) == 0 {
			return clicore.Usagef("-out-dir needs -engine")
		}
		stem := strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
		if err := unity.Check(slices.Contains(opts.Engines, "unity"), "-engine unity", "Assets/Kiln/"+stem); err != nil {
			return err
		}
		rep, err := physprop.Write(in, out, opts)
		if err != nil {
			return err
		}
		doc := PhyspropResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "physprop"}, Report: &rep}
		if unity.File != "" {
			// The editor script keeps the Editor folder earlier packages put it in, since its guid derives from its path; its #if UNITY_EDITOR guard already keeps it out of player builds.
			dir := outDir
			if dir == "" {
				dir = filepath.Dir(out)
			}
			sidecar := stem + ".physprop.unity.json"
			if err := unity.PackFiles([]unitypackage.Source{{File: filepath.Join(dir, sidecar), Path: sidecar}, {File: filepath.Join(dir, physprop.UnityScriptName), Path: "Editor/" + physprop.UnityScriptName}}); err != nil {
				return fmt.Errorf("physprop: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		if !asJSON {
			tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "BODY\tMASS KG\tVOLUME M3\tSOURCE\tCENTRE OF MASS\tINERTIA KG*M2")
			for _, b := range rep.Bodies {
				fmt.Fprintf(tw, "%s\t%.4g\t%.4g\t%s\t%s\t%s\n", b.Node, b.Mass, b.Volume, b.Source, fmtVec3(b.WorldCenterOfMass), fmtVec3(b.InertiaDiagonal))
			}
			_ = tw.Flush()
			if len(rep.Joints) > 0 {
				tw = tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "JOINT\tTYPE\tNODE\tTO\tPIVOT\tAXIS\tFROM")
				for _, j := range rep.Joints {
					to := j.To
					if to == "" {
						to = "(world)"
					}
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", j.Name, j.Type, j.Node, to, fmtVec3(j.Pivot), fmtVec3(j.Axis), j.AxisFrom)
				}
				_ = tw.Flush()
			}
			if buoyancy {
				tw = tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "BODY\tFLOATS\tWATERLINE\tDRAFT\tFREEBOARD\tGM ROLL\tGM PITCH\tSTABLE\tPONTOONS")
				for _, b := range rep.Bodies {
					if bu := b.Buoyancy; bu != nil {
						fmt.Fprintf(tw, "%s\t%t\t%.4g\t%.4g\t%.4g\t%.4g\t%.4g\t%t\t%d\n", b.Node, bu.Floats, bu.Waterline, bu.Draft, bu.Freeboard, bu.GMRoll, bu.GMPitch, bu.Stable, len(bu.Pontoons))
					}
				}
				_ = tw.Flush()
			}
			if n := rep.NSGo; n != nil && len(n.Notes) > 0 {
				tw = tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
				fmt.Fprintln(tw, "NSGO\tVALUE\tHANDLING\tDETAIL")
				for _, nt := range n.Notes {
					fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", nt.Subject, nt.Value, nt.Handling, nt.Detail)
				}
				_ = tw.Flush()
			}
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.Stderr, "warning: %s\n", w)
			}
			fmt.Fprintf(a.Stdout, "physprop: %d bodies, %.4g kg, %d joints, wrote %s and %d file(s)\n", len(rep.Bodies), rep.TotalMass, len(rep.Joints), rep.Output, len(rep.Written)-1)
			if doc.UnityPackage != "" {
				fmt.Fprintf(a.Stdout, "unitypackage: %s\n", doc.UnityPackage)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
