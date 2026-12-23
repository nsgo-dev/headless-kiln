package meshe

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshfiretruck"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshexcavatorCommand = &clikit.Command{
	Name:    "meshexcavator",
	Summary: "Generate procedural tracked crawler, urban mini, open-pit mining, demolition breaker, and wheeled municipal excavator GLBs",
	Define:  mexcDefine,
}

type mexcResult struct {
	clikit.Result
	authormeshfiretruck.MeshExcavatorReport
}

func mexcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshfiretruck.DefaultMeshExcavatorOptions()
	var (
		outPath     string
		presetStr   string
		length      float64
		width       float64
		height      float64
		boomAngle   float64
		stickAngle  float64
		bucketAngle float64
		cabYaw      float64
		segments    int
		seed        int64
		paintColor  string
		trackColor  string
		steelColor  string
		glassColor  string
		lightColor  string
		asJSON      bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&presetStr, "preset", authormeshfiretruck.DefaultMeshExcavatorPreset,
		fmt.Sprintf("excavator `preset`: %s", strings.Join(authormeshfiretruck.MeshExcavatorPresets(), ", ")))
	fs.Float64Var(&length, "length", 0, "undercarriage length in `meters` (0 uses preset default)")
	fs.Float64Var(&width, "width", 0, "undercarriage width in `meters` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "cab/house height in `meters` (0 uses preset default)")
	fs.Float64Var(&boomAngle, "boom-angle", defaults.BoomAngle, "boom elevation `degrees` (-15..85; omit for preset default)")
	fs.Float64Var(&stickAngle, "stick-angle", defaults.StickAngle, "stick pitch relative to boom in `degrees` (-150..30; omit for preset default)")
	fs.Float64Var(&bucketAngle, "bucket-angle", defaults.BucketAngle, "bucket/breaker curl relative to stick in `degrees` (-140..60; omit for preset default)")
	fs.Float64Var(&cabYaw, "cab-yaw", 0, "upper house turret yaw in `degrees` (-360..360)")
	fs.IntVar(&segments, "segments", authormeshfiretruck.DefaultMeshExcavatorSegments, "radial `segments` for cylinders, wheels and beacons (6..48)")
	fs.Int64Var(&seed, "seed", authormeshfiretruck.DefaultMeshExcavatorSeed, "deterministic PRNG `seed` for subtle hardware detail")
	fs.StringVar(&paintColor, "paint-color", "", "painted body/boom sRGB `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&trackColor, "track-color", "", "tracks/tires/undercarriage sRGB `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&steelColor, "steel-color", "", "chrome piston rods/teeth/rims sRGB `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&glassColor, "glass-color", "", "tinted cab glass sRGB `#RRGGBB` color (empty uses preset default)")
	fs.StringVar(&lightColor, "light-color", "", "emissive beacon/work-light sRGB `#RRGGBB` color (empty uses preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh excavator takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh excavator needs -o <output.glb>")
		}

		preset, err := authormeshfiretruck.ParseMeshExcavatorPreset(presetStr)
		if err != nil {
			return clikit.Usagef("-preset: %v", err)
		}

		if math.IsNaN(length) || math.IsInf(length, 0) || length < 0 {
			return clikit.Usagef("-length must be finite and >= 0, got %v", length)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if segments < 6 || segments > 48 {
			return clikit.Usagef("-segments must be in [6, 48], got %d", segments)
		}

		var boomSet, stickSet, bucketSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "boom-angle":
				boomSet = true
			case "stick-angle":
				stickSet = true
			case "bucket-angle":
				bucketSet = true
			}
		})

		if boomSet && (math.IsNaN(boomAngle) || math.IsInf(boomAngle, 0) || boomAngle < -15 || boomAngle > 85) {
			return clikit.Usagef("-boom-angle must be in [-15, 85], got %v", boomAngle)
		}
		if stickSet && (math.IsNaN(stickAngle) || math.IsInf(stickAngle, 0) || stickAngle < -150 || stickAngle > 30) {
			return clikit.Usagef("-stick-angle must be in [-150, 30], got %v", stickAngle)
		}
		if bucketSet && (math.IsNaN(bucketAngle) || math.IsInf(bucketAngle, 0) || bucketAngle < -140 || bucketAngle > 60) {
			return clikit.Usagef("-bucket-angle must be in [-140, 60], got %v", bucketAngle)
		}
		if math.IsNaN(cabYaw) || math.IsInf(cabYaw, 0) || cabYaw < -360 || cabYaw > 360 {
			return clikit.Usagef("-cab-yaw must be in [-360, 360], got %v", cabYaw)
		}

		opts := authormeshfiretruck.MeshExcavatorOptions{
			Preset:         preset,
			Length:         length,
			Width:          width,
			Height:         height,
			CabYaw:         cabYaw,
			Segments:       segments,
			Seed:           seed,
			PaintColor:     paintColor,
			TrackColor:     trackColor,
			SteelColor:     steelColor,
			GlassColor:     glassColor,
			LightColor:     lightColor,
			BoomAngleSet:   boomSet,
			StickAngleSet:  stickSet,
			BucketAngleSet: bucketSet,
		}
		if boomSet {
			opts.BoomAngle = boomAngle
		}
		if stickSet {
			opts.StickAngle = stickAngle
		}
		if bucketSet {
			opts.BucketAngle = bucketAngle
		}

		rep, err := authormeshfiretruck.WriteMeshExcavatorGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mexcResult{
			Result:              clikit.Result{Version: clikit.JSONVersion, Command: "meshexcavator"},
			MeshExcavatorReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, L=%.2fm, W=%.2fm, H=%.2fm, yaw=%.0fdeg, verts=%d, tris=%d, submeshes=%d, %d bytes)\n",
				rep.Output, rep.Preset, rep.Length, rep.Width, rep.Height, rep.CabYaw, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
