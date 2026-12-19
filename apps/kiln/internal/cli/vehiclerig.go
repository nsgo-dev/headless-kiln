package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/vehicle3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

var vehiclerigCommand = &command{
	name:    "vehiclerig",
	args:    "<model.glb>",
	summary: "Split a vehicle's wheels into hub-pivoted nodes or bones named for Unreal, Unity or NSGo, and write a vehicle3d config",
	define:  defineVehiclerig,
}

type vehiclerigResult struct {
	result
	authormeshislands.VehicleRigReport
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Config string `json:"config,omitempty"`
}

func defineVehiclerig(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		opts       authormeshislands.VehicleRigOptions
		wheelsStr  string
		outPath    string
		configPath string
		jsonOut    bool
	)
	fs.StringVar(&wheelsStr, "wheels", "auto", "wheel `mapping`: auto finds the wheels as round shells resting on the ground; CODE=node pairs such as FL=tire_a,FR=tire_b,RL=tire_c,RR=tire_d (axles F, R, M or M1, M2, ...; sides L, R) name them")
	fs.StringVar(&opts.Convention, "convention", "", "node and bone `naming`: unreal (wheel_front_left), unity (Wheel_FL with a WheelCollider_FL anchor at each hub) or nsgo (front-left, matching -config)")
	fs.BoolVar(&opts.Skeleton, "skeleton", false, "write one mesh skinned to a Root bone with a bone per wheel at its hub (unreal)")
	fs.StringVar(&opts.Forward, "forward", "", "`axis` the vehicle faces: +z, -z, +x or -x (default the longer horizontal extent, positive)")
	fs.StringVar(&opts.Drive, "drive", authormeshislands.VehicleRigRWD, "driven `wheels` in the config: fwd, rwd or awd")
	fs.StringVar(&configPath, "config", "", "also write a vehicle3d config to this .vehicle.yaml `path`")
	fs.StringVar(&outPath, "o", "", "output .glb `path` (default <input>.rig.glb beside the input)")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("expected one model path, got %d", len(args))
		}
		inPath := args[0]
		if !isMeshModel(inPath) {
			return usagef("vehiclerig takes a .glb, .gltf, .obj or .stl model, got %q", inPath)
		}
		switch opts.Convention {
		case "":
			return usagef("vehiclerig needs -convention unreal, unity or nsgo")
		case authormeshislands.VehicleRigUnreal, authormeshislands.VehicleRigUnity, authormeshislands.VehicleRigNSGo:
		default:
			return usagef("-convention must be unreal, unity or nsgo, got %q", opts.Convention)
		}
		if opts.Skeleton && opts.Convention != authormeshislands.VehicleRigUnreal {
			return usagef("-skeleton needs -convention unreal")
		}
		switch opts.Drive {
		case authormeshislands.VehicleRigFWD, authormeshislands.VehicleRigRWD, authormeshislands.VehicleRigAWD:
		default:
			return usagef("-drive must be fwd, rwd or awd, got %q", opts.Drive)
		}
		switch strings.ToLower(opts.Forward) {
		case "", "+z", "-z", "+x", "-x", "z", "x":
		default:
			return usagef("-forward must be +z, -z, +x or -x, got %q", opts.Forward)
		}
		if w := strings.TrimSpace(wheelsStr); w != "" && w != "auto" {
			m, err := authormeshislands.ParseVehicleRigWheels(w)
			if err != nil {
				return usagef("-wheels: %v", err)
			}
			opts.Wheels = m
		}
		base := strings.TrimSuffix(inPath, filepath.Ext(inPath))
		if outPath == "" {
			outPath = base + ".rig.glb"
		} else if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return usagef("-o expects a .glb path, got %q", outPath)
		}
		if configPath != "" && !strings.HasSuffix(strings.ToLower(configPath), ".yaml") {
			return usagef("-config expects a .yaml path, got %q", configPath)
		}
		opts.Name = filepath.Base(base)

		rep := vehiclerigResult{result: result{Version: jsonVersion, Command: "vehiclerig"}, Input: inPath}
		sc, ds, err := loadMeshInput(inPath)
		rep.Diagnostics = append(rep.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			if err != nil && !diag.HasErrors(ds) {
				return err
			}
			return a.finishReport(jsonOut, &rep, &rep.result, nil)
		}
		rig, err := authormeshislands.BuildVehicleRig(sc.Built, opts)
		if err != nil {
			return errors.New(strings.TrimPrefix(err.Error(), "vehiclerig: "))
		}
		rep.VehicleRigReport = rig.VehicleRigReport
		data, _, err := sceneexportglb.ExportGLB(rig.Built, nil)
		if err != nil {
			return err
		}
		if len(rig.Anchors) > 0 {
			if data, _, err = authorcrowd.UpsertSockets(data, rig.Anchors); err != nil {
				return fmt.Errorf("vehiclerig: add wheel collider anchors: %w", err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, data); err != nil {
			return err
		}
		rep.Output = outPath
		if configPath != "" {
			cfg, err := vehicle3d.EncodeConfig(rig.Config)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(configPath, cfg); err != nil {
				return err
			}
			rep.Config = configPath
		}

		return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
			fmt.Fprintf(w, "%d wheels, forward %s, body %q (%d triangles)\n", len(rep.Wheels), rep.Forward, rep.Body, rep.BodyTriangles)
			for _, wh := range rep.Wheels {
				fmt.Fprintf(w, "  %-3s %-18s hub (%.3f, %.3f, %.3f)  radius %.3f  width %.3f  rest %.3f\n", wh.Code, wh.Name, wh.Hub[0], wh.Hub[1], wh.Hub[2], wh.Radius, wh.Width, wh.RestLength)
			}
			for _, p := range []string{rep.Output, rep.Config} {
				if p != "" {
					fmt.Fprintf(w, "wrote %s\n", p)
				}
			}
		})
	}
}
