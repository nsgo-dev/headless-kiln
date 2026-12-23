package clitexpack

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

var VatCommand = &cliassemble2.Command{
	Name:    "vat",
	Args:    "<rig.glb|.gltf|scene.yaml>",
	Summary: "Bake skinned, morph or rigid-body clips into a Vertex Animation Texture (VAT) bundle (per-vertex, per-piece or per-bone PNG/EXR textures, a static rest-pose GLB with lookup UVs or skin weights, and shader metadata JSON with the decoding math)",
	Define:  defineVAT,
}

type VatResult struct {
	clicore.JSONResult
	Input        string                    `json:"input"`
	OutDir       string                    `json:"outDir"`
	MetadataFile string                    `json:"metadataFile"`
	Mode         string                    `json:"mode"`
	Format       string                    `json:"format"`
	Clip         string                    `json:"clip"`
	Clips        []sceneclothproxy.VATClip `json:"clips"`
	VertexCount  int                       `json:"vertexCount"`
	PieceCount   int                       `json:"pieceCount,omitempty"`
	BoneCount    int                       `json:"boneCount,omitempty"`
	FrameCount   int                       `json:"frameCount"`
	FPS          int                       `json:"fps"`
	Duration     float64                   `json:"duration"`
	TexWidth     int                       `json:"texWidth"`
	TexHeight    int                       `json:"texHeight"`
	RowsPerFrame int                       `json:"rowsPerFrame"`
	DeltaMode    bool                      `json:"deltaMode"`
	BitDepth     int                       `json:"bitDepth"`
	BoundsMin    [3]float64                `json:"boundsMin"`
	BoundsMax    [3]float64                `json:"boundsMax"`
	PosTexture   string                    `json:"posTexture,omitempty"`
	NormTexture  string                    `json:"normTexture,omitempty"`
	RotTexture   string                    `json:"rotTexture,omitempty"`
	BoneTexture  string                    `json:"boneTexture,omitempty"`
	MeshFile     string                    `json:"meshFile"`
	NSGo         *VATNSGo                  `json:"nsgo,omitempty"`
}

func defineVAT(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		mode     string
		clipName string
		clipList string
		format   string
		fps      int
		frames   int
		maxWidth int
		delta    bool
		bitDepth int
		objectID string
		nsgo     bool
		nsgoTime float64
		asJSON   bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for the textures, mesh.glb and vat.json (default out/<name>-vat)")
	fs.StringVar(&mode, "mode", sceneclothproxy.VATModeSoft, "bake `mode`: soft writes one texel per vertex (pos and norm textures); rigid writes one texel per rigid piece (pos and rot textures), for rigidbody or destruct output and node animation; bones writes three texels per bone (a bones texture of skinning matrices) and keeps the mesh's joints and weights, for GPU crowds")
	fs.StringVar(&clipName, "clip", "", "embedded glTF animation clip `name` to bake (default every clip, stacked as -clips would)")
	fs.StringVar(&clipList, "clips", "", "comma-separated embedded clip `names` to stack by rows into one texture, listed in vat.json's clip table (excludes -clip)")
	fs.StringVar(&format, "format", "", "texture `format`: png8, png16, exr-half or exr-float (default png16, or png8 with -bit-depth 8 or -nsgo; bones mode takes exr-half or exr-float, default exr-float)")
	fs.IntVar(&fps, "fps", sceneclothproxy.DefaultVATFPS, "sampling frame rate in `fps` (1-240)")
	fs.IntVar(&frames, "frames", 0, "explicit sampled frame count `N` spanning the clip duration (0 derives N from duration * fps)")
	fs.IntVar(&maxWidth, "max-width", sceneclothproxy.DefaultVATMaxWidth, "maximum VAT texture width in `pixels` before wrapping vertices onto multiple rows per frame (1-16384)")
	fs.BoolVar(&delta, "delta", false, "encode per-vertex position deltas (posed - rest) instead of absolute posed positions")
	fs.IntVar(&bitDepth, "bit-depth", sceneclothproxy.DefaultVATBitDepth, "VAT PNG channel bit depth `N` (16 for NRGBA64 or 8 for NRGBA)")
	fs.StringVar(&objectID, "object", "", "optional object `id` (and descendants) to bake instead of the whole scene")
	fs.BoolVar(&nsgo, "nsgo", false, "also write an NSGo Game player into the bundle's nsgo directory: kiln_vat.wgsl, a <name>.material.yaml binding the textures and vat.json's constants, <name>.glb (the rest-pose mesh as one primitive in texel order), and beside vat.json a <name>.scene.yaml drawing it; soft mode only, and png8, the default with it, since NSGo Game reads textures at 8 bits")
	fs.Float64Var(&nsgoTime, "nsgo-time", 0, "playback time in `seconds` the -nsgo material starts at (its vat_time param, which a game sets each frame), so kiln render shows that pose")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("vat takes one rigged or animated model/scene file, got %d arguments", len(args))
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be between 1 and 240, got %d", fps)
		}
		if frames < 0 {
			return clicore.Usagef("-frames must be >= 0, got %d", frames)
		}
		if maxWidth < 1 || maxWidth > 16384 {
			return clicore.Usagef("-max-width must be between 1 and 16384, got %d", maxWidth)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return clicore.Usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}
		if mode != sceneclothproxy.VATModeSoft && mode != sceneclothproxy.VATModeRigid && mode != sceneclothproxy.VATModeBones {
			return clicore.Usagef("-mode must be soft, rigid or bones, got %q", mode)
		}
		if delta && mode != sceneclothproxy.VATModeSoft {
			return clicore.Usagef("-delta applies to -mode soft only")
		}
		if mode == sceneclothproxy.VATModeBones && maxWidth < 3 {
			return clicore.Usagef("-mode bones needs -max-width >= 3, one bone's three texels, got %d", maxWidth)
		}
		var clips []string
		if strings.TrimSpace(clipList) != "" {
			if strings.TrimSpace(clipName) != "" {
				return clicore.Usagef("-clip and -clips are mutually exclusive")
			}
			for _, c := range strings.Split(clipList, ",") {
				c = strings.TrimSpace(c)
				if c == "" {
					return clicore.Usagef("-clips has an empty clip name: %q", clipList)
				}
				clips = append(clips, c)
			}
		}
		bitDepthSet, nsgoTimeSet := false, false
		fs.Visit(func(f *flag.Flag) {
			bitDepthSet = bitDepthSet || f.Name == "bit-depth"
			nsgoTimeSet = nsgoTimeSet || f.Name == "nsgo-time"
		})
		if nsgoTimeSet && !nsgo {
			return clicore.Usagef("-nsgo-time needs -nsgo")
		}
		if math.IsNaN(nsgoTime) || math.IsInf(nsgoTime, 0) || nsgoTime < 0 {
			return clicore.Usagef("-nsgo-time must be a finite time >= 0, got %v", nsgoTime)
		}
		if nsgo {
			// NSGo Game uploads every params.texture as RGBA8 (render3d texture.go:163 and :709 of v0.7.0), truncating png16 to 8 bits and reading no EXR, so its player takes png8 bundles only (https://github.com/nsgo-dev/nsgo-game/issues/4118).
			switch {
			case mode != sceneclothproxy.VATModeSoft:
				return clicore.Usagef("-nsgo plays -mode soft bundles only: NSGo Game gives custom shaders no TEXCOORD_1 or JOINTS_0, which rigid and bones modes look up")
			case format == "" && !bitDepthSet:
				format = sceneclothproxy.VATFormatPNG8
			case format != sceneclothproxy.VATFormatPNG8 && (format != "" || bitDepth != 8):
				got := format
				if got == "" {
					got = fmt.Sprintf("-bit-depth %d", bitDepth)
				}
				return clicore.Usagef("-nsgo needs png8 textures, since NSGo Game reads textures at 8 bits per channel, got %s", got)
			}
		}
		switch format {
		case "":
		case sceneclothproxy.VATFormatPNG8, sceneclothproxy.VATFormatPNG16, sceneclothproxy.VATFormatEXRHalf, sceneclothproxy.VATFormatEXRFloat:
			if bitDepthSet {
				return clicore.Usagef("-bit-depth and -format are mutually exclusive; png8 and png16 name the bit depth")
			}
			bitDepth = 0
		default:
			return clicore.Usagef("-format must be png8, png16, exr-half or exr-float, got %q", format)
		}
		if mode == sceneclothproxy.VATModeBones {
			if bitDepthSet {
				return clicore.Usagef("-bit-depth applies to PNG textures; -mode bones writes EXR")
			}
			if strings.HasPrefix(format, "png") {
				return clicore.Usagef("-mode bones writes exr-half or exr-float, got %q", format)
			}
			bitDepth = 0
		}

		inPath := args[0]
		sc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
		if err != nil {
			if asJSON && len(ds) > 0 {
				_ = clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "vat", OK: false, Error: err.Error(), Diagnostics: ds})
				return clicore.ErrReported
			}
			return err
		}
		if ds == nil {
			ds = []diag.Diagnostic{}
		}

		res, err := sceneclothproxy.BakeVAT(sc.Built, sceneclothproxy.VATBakeOptions{
			Mode:       mode,
			Clip:       strings.TrimSpace(clipName),
			Clips:      clips,
			Format:     format,
			FPS:        fps,
			Frames:     frames,
			MaxWidth:   maxWidth,
			Delta:      delta,
			BitDepth:   bitDepth,
			ObjectID:   strings.TrimSpace(objectID),
			MergedMesh: nsgo,
		})
		if err != nil {
			if asJSON {
				_ = clicore.WriteJSON(a.Stdout, clicore.JSONResult{Version: clicore.JsonVersion, Command: "vat", OK: false, Error: err.Error(), Diagnostics: ds})
				return clicore.ErrReported
			}
			return err
		}

		if outDir == "" {
			outDir = filepath.Join("out", stem+"-vat")
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		metaPath, err := WriteVATBundle(outDir, res)
		if err != nil {
			return err
		}

		var nsgoFiles *VATNSGo
		if nsgo {
			if nsgoFiles, err = writeVATNSGo(outDir, stem, res, nsgoTime); err != nil {
				return err
			}
		}

		m := res.Metadata
		if asJSON {
			return clicore.WriteJSON(a.Stdout, VatResult{
				JSONResult:   clicore.JSONResult{Version: clicore.JsonVersion, Command: "vat", OK: true, Diagnostics: ds},
				Input:        inPath,
				OutDir:       outDir,
				MetadataFile: metaPath,
				Mode:         m.Mode,
				Format:       m.Format,
				Clip:         m.Clip,
				Clips:        m.Clips,
				VertexCount:  m.VertexCount,
				PieceCount:   m.PieceCount,
				BoneCount:    m.BoneCount,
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
				RotTexture:   m.RotTexture,
				BoneTexture:  m.BoneTexture,
				MeshFile:     m.MeshFile,
				NSGo:         nsgoFiles,
			})
		}
		if nsgoFiles != nil {
			defer fmt.Fprintf(a.Stdout, "wrote NSGo Game player %s (shader %s, mesh %s, scene %s)\n", nsgoFiles.Material, nsgoFiles.Shader, nsgoFiles.Mesh, nsgoFiles.Scene)
		}

		if m.Mode == sceneclothproxy.VATModeBones {
			fmt.Fprintf(a.Stdout, "wrote bones VAT bundle to %s (clip=%q, %d bones, %d verts, %d frames @ %d fps, %dx%d %s, rows/frame=%d)\n",
				outDir, m.Clip, m.BoneCount, m.VertexCount, m.FrameCount, m.FPS, m.TexWidth, m.TexHeight, m.Format, m.RowsPerFrame)
			return nil
		}
		if m.Mode == sceneclothproxy.VATModeRigid {
			fmt.Fprintf(a.Stdout, "wrote rigid VAT bundle to %s (clip=%q, %d pieces, %d verts, %d frames @ %d fps, %dx%d %s, rows/frame=%d)\n",
				outDir, m.Clip, m.PieceCount, m.VertexCount, m.FrameCount, m.FPS, m.TexWidth, m.TexHeight, m.Format, m.RowsPerFrame)
			return nil
		}
		encoding := "absolute"
		if m.DeltaMode {
			encoding = "delta"
		}
		if m.Format == sceneclothproxy.VATFormatPNG8 || m.Format == sceneclothproxy.VATFormatPNG16 {
			fmt.Fprintf(a.Stdout, "wrote VAT bundle to %s (clip=%q, %d verts, %d frames @ %d fps, %dx%d %d-bit %s, rows/frame=%d)\n",
				outDir, m.Clip, m.VertexCount, m.FrameCount, m.FPS, m.TexWidth, m.TexHeight, m.BitDepth, encoding, m.RowsPerFrame)
			return nil
		}
		fmt.Fprintf(a.Stdout, "wrote VAT bundle to %s (clip=%q, %d verts, %d frames @ %d fps, %dx%d %s %s, rows/frame=%d)\n",
			outDir, m.Clip, m.VertexCount, m.FrameCount, m.FPS, m.TexWidth, m.TexHeight, m.Format, encoding, m.RowsPerFrame)
		return nil
	}
}

// WriteVATBundle writes a VAT bake into outDir, which must exist: its textures, the rest mesh and vat.json, whose path it returns.
func WriteVATBundle(outDir string, res *sceneclothproxy.VATBakeResult) (string, error) {
	meshPath := filepath.Join(outDir, res.Metadata.MeshFile)
	metaPath := filepath.Join(outDir, "vat.json")

	float := res.Metadata.Format == sceneclothproxy.VATFormatEXRFloat
	for _, tex := range []struct {
		name string
		png  image.Image
		exr  *mediaexr.LinearImage
	}{
		{res.Metadata.PosTexture, res.PositionImage, res.PositionEXR},
		{res.Metadata.NormTexture, res.NormalImage, res.NormalEXR},
		{res.Metadata.RotTexture, res.RotationImage, res.RotationEXR},
		{res.Metadata.BoneTexture, nil, res.BoneEXR},
	} {
		var err error
		switch {
		case tex.name == "":
			continue
		case tex.exr != nil:
			err = mediaexr.WriteLinearEXR(filepath.Join(outDir, tex.name), tex.exr, float)
		default:
			err = mediaexr.WritePNG(filepath.Join(outDir, tex.name), tex.png)
		}
		if err != nil {
			return "", err
		}
	}
	if err := mediaexr.WriteFile(meshPath, res.StaticMeshGLB); err != nil {
		return "", err
	}

	var metaBuf bytes.Buffer
	enc := json.NewEncoder(&metaBuf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(res.Metadata); err != nil {
		return "", fmt.Errorf("encode vat metadata: %w", err)
	}
	if err := mediaexr.WriteFile(metaPath, metaBuf.Bytes()); err != nil {
		return "", err
	}
	return metaPath, nil
}
