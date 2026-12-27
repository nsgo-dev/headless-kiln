package meshro

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshrobotCommand = &clikit.Command{
	Name:    "meshrobot",
	Summary: "Generate procedural sci-fi helper bots, bipedal combat mechs, 6-wheeled rovers, retro tin robots and steampunk automatons as GLB",
	Define:  mrbtDefine,
}

type mrbtResult struct {
	clikit.Result
	authormeshchair.MeshRobotReport
}

func mrbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		styleStr   string
		height     float64
		glow       bool
		bodyColor  string
		jointColor string
		glowColor  string
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&styleStr, "style", authormeshchair.DefaultMeshRobotStyle,
		fmt.Sprintf("robot `style`: %s; kiln gen mesh mech is the full version of mech and kiln gen mesh rover of rover", strings.Join(authormeshchair.MeshRobotStyles(), ", ")))
	fs.Float64Var(&height, "height", 0, "overall robot height in `meters` (0 uses style default: 1.2 helper/retro, 2.4 mech, 0.9 rover, 1.8 automaton)")
	fs.BoolVar(&glow, "lit", authormeshchair.DefaultMeshRobotGlow, "illuminate visor eyes, chest core and status LEDs with emissive PBR")
	fs.StringVar(&bodyColor, "body-color", "", "chassis/armor sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&jointColor, "joint-color", "", "joints/limbs sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive visor/eye sRGB `#RRGGBB` color (empty uses style default)")
	fs.Int64Var(&seed, "seed", authormeshchair.DefaultMeshRobotSeed, "deterministic RNG `seed` for subtle pose and proportion variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh robot takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh robot needs -o <output.glb>")
		}

		style, err := authormeshchair.ParseMeshRobotStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be >= 0 and finite, got %v", height)
		}
		if strings.TrimSpace(bodyColor) != "" {
			if _, err := authormeshchair.ParseMeshRobotColor(bodyColor); err != nil {
				return clikit.Usagef("-body-color: %v", err)
			}
		}
		if strings.TrimSpace(jointColor) != "" {
			if _, err := authormeshchair.ParseMeshRobotColor(jointColor); err != nil {
				return clikit.Usagef("-joint-color: %v", err)
			}
		}
		if strings.TrimSpace(glowColor) != "" {
			if _, err := authormeshchair.ParseMeshRobotColor(glowColor); err != nil {
				return clikit.Usagef("-glow-color: %v", err)
			}
		}

		opts := authormeshchair.MeshRobotOptions{
			Style:      style,
			Height:     height,
			Glow:       glow,
			BodyColor:  bodyColor,
			JointColor: jointColor,
			GlowColor:  glowColor,
			Seed:       seed,
		}

		rep, err := authormeshchair.BuildMeshRobotGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrbtResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshrobot"},
			MeshRobotReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2fm, %d verts, %d tris, %d submeshes, %d bytes)\n",
				rep.Output, rep.Style, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes, rep.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
