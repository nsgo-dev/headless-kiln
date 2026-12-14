package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var vatCommand = &command{
	name:    "vat",
	args:    "<rig.glb|.gltf|scene.yaml>",
	summary: "Bake a skinned or morph-animated clip into a Vertex Animation Texture (VAT) bundle (position/normal PNGs, static rest-pose GLB with UV2 lookup coordinates, and shader metadata JSON)",
	define:  defineVAT,
}

type vatResult struct {
	result
	Input        string     `json:"input"`
	OutDir       string     `json:"outDir"`
	MetadataFile string     `json:"metadataFile"`
	Clip         string     `json:"clip"`
	VertexCount  int        `json:"vertexCount"`
	FrameCount   int        `json:"frameCount"`
	FPS          int        `json:"fps"`
	Duration     float64    `json:"duration"`
	TexWidth     int        `json:"texWidth"`
	TexHeight    int        `json:"texHeight"`
	RowsPerFrame int        `json:"rowsPerFrame"`
	DeltaMode    bool       `json:"deltaMode"`
	BitDepth     int        `json:"bitDepth"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
	PosTexture   string     `json:"posTexture"`
	NormTexture  string     `json:"normTexture"`
	MeshFile     string     `json:"meshFile"`
}

func defineVAT(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		clipName string
		fps      int
		frames   int
		maxWidth int
		delta    bool
		bitDepth int
		objectID string
		asJSON   bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for pos.png, norm.png, mesh.glb and vat.json (default out/<name>-vat)")
	fs.StringVar(&clipName, "clip", "", "embedded glTF animation clip `name` to bake (defaults to the first embedded clip)")
	fs.IntVar(&fps, "fps", scene.DefaultVATFPS, "sampling frame rate in `fps` (1-240)")
	fs.IntVar(&frames, "frames", 0, "explicit sampled frame count `N` spanning the clip duration (0 derives N from duration * fps)")
	fs.IntVar(&maxWidth, "max-width", scene.DefaultVATMaxWidth, "maximum VAT texture width in `pixels` before wrapping vertices onto multiple rows per frame (1-16384)")
	fs.BoolVar(&delta, "delta", false, "encode per-vertex position deltas (posed - rest) instead of absolute posed positions")
	fs.IntVar(&bitDepth, "bit-depth", scene.DefaultVATBitDepth, "VAT PNG channel bit depth `N` (16 for NRGBA64 or 8 for NRGBA)")
	fs.StringVar(&objectID, "object", "", "optional object `id` (and descendants) to bake instead of the whole scene")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("vat takes one rigged or animated model/scene file, got %d arguments", len(args))
		}
		if fps < 1 || fps > 240 {
			return usagef("-fps must be between 1 and 240, got %d", fps)
		}
		if frames < 0 {
			return usagef("-frames must be >= 0, got %d", frames)
		}
		if maxWidth < 1 || maxWidth > 16384 {
			return usagef("-max-width must be between 1 and 16384, got %d", maxWidth)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}

		inPath := args[0]
		sc, ds, stem, err := loadBakeInput(inPath)
		if err != nil {
			if asJSON && len(ds) > 0 {
				_ = writeJSON(a.stdout, result{Version: jsonVersion, Command: "vat", OK: false, Error: err.Error(), Diagnostics: ds})
				return errReported
			}
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}

		res, err := scene.BakeVAT(sc.Built, scene.VATBakeOptions{
			Clip:     strings.TrimSpace(clipName),
			FPS:      fps,
			Frames:   frames,
			MaxWidth: maxWidth,
			Delta:    delta,
			BitDepth: bitDepth,
			ObjectID: strings.TrimSpace(objectID),
		})
		if err != nil {
			if asJSON {
				_ = writeJSON(a.stdout, result{Version: jsonVersion, Command: "vat", OK: false, Error: err.Error(), Diagnostics: ds})
				return errReported
			}
			return err
		}

		if outDir == "" {
			outDir = filepath.Join("out", stem+"-vat")
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		posPath := filepath.Join(outDir, res.Metadata.PosTexture)
		normPath := filepath.Join(outDir, res.Metadata.NormTexture)
		meshPath := filepath.Join(outDir, res.Metadata.MeshFile)
		metaPath := filepath.Join(outDir, "vat.json")

		if err := media.WritePNG(posPath, res.PositionImage); err != nil {
			return err
		}
		if err := media.WritePNG(normPath, res.NormalImage); err != nil {
			return err
		}
		if err := media.WriteFile(meshPath, res.StaticMeshGLB); err != nil {
			return err
		}

		var metaBuf bytes.Buffer
		enc := json.NewEncoder(&metaBuf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(res.Metadata); err != nil {
			return fmt.Errorf("encode vat metadata: %w", err)
		}
		if err := media.WriteFile(metaPath, metaBuf.Bytes()); err != nil {
			return err
		}

		m := res.Metadata
		if asJSON {
			return writeJSON(a.stdout, vatResult{
				result:       result{Version: jsonVersion, Command: "vat", OK: true, Diagnostics: ds},
				Input:        inPath,
				OutDir:       outDir,
				MetadataFile: metaPath,
				Clip:         m.Clip,
				VertexCount:  m.VertexCount,
				FrameCount:   m.FrameCount,
				FPS:          m.FPS,
				Duration:     m.Duration,
				TexWidth:     m.TexWidth,
				TexHeight:    m.TexHeight,
				RowsPerFrame: m.RowsPerFrame,
				DeltaMode:    m.DeltaMode,
				BitDepth:     m.BitDepth,
				BoundsMin:    m.BoundsMin,
				BoundsMax:    m.BoundsMax,
				PosTexture:   m.PosTexture,
				NormTexture:  m.NormTexture,
				MeshFile:     m.MeshFile,
			})
		}

		mode := "absolute"
		if m.DeltaMode {
			mode = "delta"
		}
		fmt.Fprintf(a.stdout, "wrote VAT bundle to %s (clip=%q, %d verts, %d frames @ %d fps, %dx%d %d-bit %s, rows/frame=%d)\n",
			outDir, m.Clip, m.VertexCount, m.FrameCount, m.FPS, m.TexWidth, m.TexHeight, m.BitDepth, mode, m.RowsPerFrame)
		return nil
	}
}
