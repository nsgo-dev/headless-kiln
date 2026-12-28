package clipose

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var DissolveCommand = &cliassemble2.Command{
	Name:    "dissolve",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Dissolve listed edges, edge loops, vertex groups or vertices, merging the faces around them (Blender Dissolve Edges and Dissolve Vertices)",
	Define:  defineDissolve,
}

type DissolveResult struct {
	clicore.JSONResult
	Input    string   `json:"input"`
	File     string   `json:"file,omitempty"`
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Bytes    int      `json:"bytes,omitempty"`
	authormeshdecimate.DissolveReport
}

func defineDissolve(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out       string
		edgesFile string
		loopsFile string
		vertsFile string
		vgroups   string
		keepVerts bool
		asJSON    bool
	)
	fs.StringVar(&out, "o", "", "output mesh `file` ending in "+clibakemaps.MeshFormatExts+" (default out/<name>-dissolved.glb)")
	fbxSmoothing := clibakemaps.DefineFBXSmoothing(fs)
	fs.StringVar(&edgesFile, "edges", "", "dissolve the edges this `file` lists: per line two vertex indices of a part (\"i j\") or two positions (\"x1 y1 z1 x2 y2 z2\"), or JSON [[i, j], [[x, y, z], [x, y, z]]], each pair joined along the shortest chain of edges (the format kiln uv -seams edges:<file> reads)")
	fs.StringVar(&loopsFile, "loops", "", "dissolve the edge loop through each edge this `file` lists (same format as -edges), running straight on through every vertex where four quads meet")
	fs.StringVar(&vertsFile, "verts", "", "dissolve the vertices this `file` lists: per line a vertex index of a part (\"i\") or a position (\"x y z\"), or JSON [i, [x, y, z]]")
	fs.StringVar(&vgroups, "vgroup", "", "comma-separated vertex group `names` whose inside edges (both ends weighted 0.5 or more) to dissolve: a joint, joint:<name>, color:r|g|b|a or a _CUSTOM attribute")
	fs.BoolVar(&keepVerts, "keep-verts", false, "keep the vertices dissolving edges leaves between only two edges (Blender's Dissolve Vertices off)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("dissolve takes one model or scene file, got %d arguments", len(args))
		}
		opts := authormeshdecimate.DissolveOptions{KeepVertices: keepVerts}
		if f := strings.TrimSpace(edgesFile); f != "" {
			l, err := authormeshselect.ReadEdges(f, os.ReadFile)
			if err != nil {
				return clicore.Usagef("-edges: %v", err)
			}
			opts.Edges = append(opts.Edges, l)
		}
		if f := strings.TrimSpace(loopsFile); f != "" {
			l, err := authormeshselect.ReadEdges(f, os.ReadFile)
			if err != nil {
				return clicore.Usagef("-loops: %v", err)
			}
			opts.Loops = append(opts.Loops, l)
		}
		if f := strings.TrimSpace(vertsFile); f != "" {
			l, err := authormeshselect.ReadVertices(f, os.ReadFile)
			if err != nil {
				return clicore.Usagef("-verts: %v", err)
			}
			opts.Vertices = append(opts.Vertices, l)
		}
		for name := range strings.SplitSeq(vgroups, ",") {
			if name = strings.TrimSpace(name); name != "" {
				opts.VGroups = append(opts.VGroups, name)
			}
		}
		if len(opts.Edges) == 0 && len(opts.Loops) == 0 && len(opts.Vertices) == 0 && len(opts.VGroups) == 0 {
			return clicore.Usagef("dissolve needs -edges, -loops, -verts or -vgroup")
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-dissolved.glb")
		}
		format, ok := clibakemaps.MeshFormat(out)
		if !ok {
			return clicore.Usagef("-o %q must end with %s", out, clibakemaps.MeshFormatExts)
		}

		doc := DissolveResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "dissolve"},
			Input:      inPath,
			Format:     format,
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := authormeshdecimate.DissolveBuilt(sc.Built, opts)
		if err != nil {
			return err
		}
		doc.DissolveReport = rep

		var outBytes []byte
		var sidecars []sceneexportmesh.MeshFile
		switch format {
		case "glb":
			var modelAnims []scenemodel.GLBAnimation
			clips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			outBytes, _, err = sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return err
			}
		default:
			var eds []diag.Diagnostic
			outBytes, _, sidecars, eds, err = clibakemaps.EncodeMeshFile(sc.Built, format, inPath, out, sceneexportsolid.SolidOptions{FBXSmoothing: *fbxSmoothing, Name: stem})
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, eds...)
			diag.Sort(doc.Diagnostics)
			if diag.HasErrors(eds) {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		if doc.Sidecars, err = clibakemaps.WriteMeshFiles(out, sidecars); err != nil {
			return err
		}

		doc.File = out
		doc.Bytes = len(outBytes)

		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (verts %d->%d, tris %d->%d, dissolved-edges %d, dissolved-verts %d, kept-edges %d, %d bytes)\n",
				out,
				rep.VerticesBefore, rep.VerticesAfter,
				rep.TrianglesBefore, rep.TrianglesAfter,
				rep.DissolvedEdges, rep.DissolvedVertices, rep.KeptEdges, doc.Bytes)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
