package meshro

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
)

var MeshrobotCommand = &clikit.Command{
	Name:    "meshrobot",
	Summary: "Generate procedural sci-fi helper bots, bipedal combat mechs, 6-wheeled rovers, retro tin robots and steampunk automatons as GLB",
	Define:  mrbtDefine,
}

type mrbtResult struct {
	clikit.Result
	author.MeshRobotReport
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
	fs.StringVar(&styleStr, "style", author.DefaultMeshRobotStyle,
		fmt.Sprintf("robot `style`: %s", strings.Join(author.MeshRobotStyles(), ", ")))
	fs.Float64Var(&height, "height", 0, "overall robot height in `meters` (0 uses style default: 1.2 helper/retro, 2.4 mech, 0.9 rover, 1.8 automaton)")
	fs.BoolVar(&glow, "glow", author.DefaultMeshRobotGlow, "illuminate visor eyes, chest core and status LEDs with emissive PBR")
	fs.StringVar(&bodyColor, "body-color", "", "chassis/armor sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&jointColor, "joint-color", "", "joints/limbs sRGB `#RRGGBB` color (empty uses style default)")
	fs.StringVar(&glowColor, "glow-color", "", "emissive visor/eye sRGB `#RRGGBB` color (empty uses style default)")
	fs.Int64Var(&seed, "seed", author.DefaultMeshRobotSeed, "deterministic RNG `seed` for subtle pose and proportion variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("meshrobot takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshrobot needs -o <output.glb>")
		}

		style, err := author.ParseMeshRobotStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be >= 0 and finite, got %v", height)
		}
		if strings.TrimSpace(bodyColor) != "" {
			if _, err := author.ParseMeshRobotColor(bodyColor); err != nil {
				return clikit.Usagef("-body-color: %v", err)
			}
		}
		if strings.TrimSpace(jointColor) != "" {
			if _, err := author.ParseMeshRobotColor(jointColor); err != nil {
				return clikit.Usagef("-joint-color: %v", err)
			}
		}
		if strings.TrimSpace(glowColor) != "" {
			if _, err := author.ParseMeshRobotColor(glowColor); err != nil {
				return clikit.Usagef("-glow-color: %v", err)
			}
		}

		opts := author.MeshRobotOptions{
			Style:      style,
			Height:     height,
			Glow:       glow,
			BodyColor:  bodyColor,
			JointColor: jointColor,
			GlowColor:  glowColor,
			Seed:       seed,
		}

		rep, err := author.BuildMeshRobotGLB(outPath, opts)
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
