package cliassemble2

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// decalCommand projects a surface-conforming subdivided UV0 mesh decal onto a curved 3D mesh.
var DecalCommand = &Command{
	Name:    "decal",
	Args:    "<target>",
	Summary: "Project a surface-conforming mesh decal onto a curved 3D mesh",
	Define:  defineDecal,
}

func defineDecal(a *App, fs *flag.FlagSet) func([]string) error {
	var (
		out       string
		posStr    string
		dirStr    string
		alignNorm bool
		sizeStr   string
		rotDeg    float64
		subdiv    int
		offset    float64
		depth     float64
		maxAngle  float64
		texPath   string
		colorHex  string
		name      string
		decalOnly bool
		layer     float64
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&posStr, "pos", "", "projector origin `x,y,z` in world metres (default: in front of target +Z)")
	fs.StringVar(&dirStr, "dir", "", "projection direction `dx,dy,dz` (default: auto-aimed from -pos toward target center)")
	fs.BoolVar(&alignNorm, "normal", false, "align projection direction to the negated target surface normal at the center hit point")
	fs.StringVar(&sizeStr, "size", "0.5,0.5", "decal dimensions `w,h` in metres (or single `s` for square)")
	fs.Float64Var(&rotDeg, "rot", 0, "roll angle in `degrees` counter-clockwise around the projection axis")
	fs.IntVar(&subdiv, "subdiv", sceneobject.DefaultDecalSubdiv, fmt.Sprintf("grid subdivision `N` producing an NxN quad grid (1-%d)", sceneobject.MaxDecalSubdiv))
	fs.Float64Var(&offset, "offset", sceneobject.DefaultDecalOffset, "surface lift along the interpolated target normal in `metres` to prevent Z-fighting")
	fs.Float64Var(&depth, "depth", 0, "maximum distance in `metres` from the hit plane before clipping overhang (0 = auto max(w,h))")
	fs.Float64Var(&maxAngle, "max-angle", 0, "drop grid points whose surface normal turns more than this many `degrees` (0-180) from the reversed projection direction, keeping the decal off steep and back faces (0 = no limit)")
	fs.StringVar(&texPath, "texture", "", "PNG or JPEG decal sticker texture `file` (uses alpha blend)")
	fs.StringVar(&colorHex, "color", "", "sRGB decal base color `#rrggbb` or `#rrggbbaa`")
	fs.StringVar(&name, "name", "decal", "node and material `name` for the decal part")
	fs.BoolVar(&decalOnly, "decal-only", false, "export only the conformed decal mesh without the target mesh")
	fs.Float64Var(&layer, "depth-layer", 0, "write the decal material's glTF extras.depthLayer, the coplanar draw `layer` (-16 to 16) NSGo Game draws it on over the target's 0, beside -offset (0 writes none)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("decal takes one target mesh file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("decal requires -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if subdiv < 1 || subdiv > sceneobject.MaxDecalSubdiv {
			return clicore.Usagef("-subdiv must be between 1 and %d, got %d", sceneobject.MaxDecalSubdiv, subdiv)
		}
		if math.IsNaN(rotDeg) || math.IsInf(rotDeg, 0) {
			return clicore.Usagef("-rot must be finite, got %v", rotDeg)
		}
		if math.IsNaN(offset) || math.IsInf(offset, 0) {
			return clicore.Usagef("-offset must be finite, got %v", offset)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clicore.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if math.IsNaN(maxAngle) || maxAngle < 0 || maxAngle > 180 {
			return clicore.Usagef("-max-angle must be in [0, 180], got %v", maxAngle)
		}
		if err := sceneexportglb.ValidateDepthLayer(layer); err != nil {
			return clicore.Usagef("-depth-layer %v", err)
		}

		sizeWH, err := clispatial.ParseDecalSize(sizeStr)
		if err != nil {
			return clicore.Usagef("-size: %v", err)
		}

		opts := sceneobject.DecalOptions{
			Name:        strings.TrimSpace(name),
			AlignNormal: alignNorm,
			Size:        sizeWH,
			RotDeg:      rotDeg,
			Subdiv:      subdiv,
			Offset:      offset,
			OffsetSet:   true,
			Depth:       depth,
			MaxAngle:    maxAngle,
			TexturePath: strings.TrimSpace(texPath),
			ColorHex:    strings.TrimSpace(colorHex),
			DecalOnly:   decalOnly,
		}

		if strings.TrimSpace(posStr) != "" {
			pos, err := clispatial.ParseVec3CSV(posStr)
			if err != nil {
				return clicore.Usagef("-pos: %v", err)
			}
			opts.Pos = pos
			opts.HasPos = true
		}
		if strings.TrimSpace(dirStr) != "" {
			dir, err := clispatial.ParseVec3CSV(dirStr)
			if err != nil {
				return clicore.Usagef("-dir: %v", err)
			}
			if dir[0]*dir[0]+dir[1]*dir[1]+dir[2]*dir[2] < 1e-24 {
				return clicore.Usagef("-dir must be non-zero")
			}
			opts.Dir = dir
			opts.HasDir = true
		}
		if opts.ColorHex != "" {
			if _, _, _, _, _, err := scenelod.ParseHexColorRGBA(opts.ColorHex); err != nil {
				return clicore.Usagef("-color: %v", err)
			}
		}

		targetPath := args[0]
		targetScene, ds, _, err := clibakemaps.LoadBakeInput(targetPath)
		if err != nil {
			return err
		}

		doc := clispatial.DecalResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "decal",
				Diagnostics: ds,
			},
			Target:    targetPath,
			DecalOnly: decalOnly,
		}
		if diag.HasErrors(ds) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}

		outScene, rep, err := sceneobject.ProjectMeshDecal(targetScene, opts)
		if err != nil {
			return err
		}

		glbBytes, expReport, err := sceneexportglb.ExportGLB(outScene.Built, nil)
		if err != nil {
			return err
		}
		if layer != 0 {
			if glbBytes, err = sceneexportglb.SetMaterialDepthLayer(glbBytes, rep.Name, float32(layer)); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc.DecalReport = rep
		doc.File = out
		doc.Bytes = len(glbBytes)
		doc.Meshes = expReport.Meshes
		doc.Materials = expReport.Materials

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "projected decal %q onto %s: %d/%d grid hits, %d triangles (%.1f%% coverage) -> %s (%d bytes)\n",
				rep.Name, targetPath, rep.HitVertices, rep.TotalVertices, rep.Triangles, rep.Coverage*100, out, len(glbBytes))
		})
	}
}
