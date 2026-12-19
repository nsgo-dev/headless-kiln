package cliuv

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

var PartitionCommand = &cliassemble2.Command{
	Name:    "partition",
	Args:    "<level.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Partition a level into 2D (XZ) or 3D (XYZ) spatial grid chunks with Forsyth vertex-cache optimization and a chunks.json streaming manifest",
	Define:  definePartition,
}

type PartitionResult struct {
	clicore.JSONResult
	Input    string `json:"input"`
	OutDir   string `json:"outDir,omitempty"`
	Manifest string `json:"manifest,omitempty"`
	sceneperf.PartitionManifest
}

func definePartition(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir    string
		chunkSize float64
		modeStr   string
		asJSON    bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for chunk_*.glb files and chunks.json (default out/<name>-chunks)")
	fs.Float64Var(&chunkSize, "chunk-size", sceneperf.DefaultPartitionChunkSize, "world-space edge `length` of each spatial grid cell")
	fs.StringVar(&modeStr, "mode", string(sceneperf.PartitionMode2D), "spatial grid `mode`: 2d (XZ) or 3d (XYZ)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("partition takes one level model or scene file, got %d arguments", len(args))
		}
		if chunkSize <= 0 || math.IsNaN(chunkSize) || math.IsInf(chunkSize, 0) {
			return clicore.Usagef("-chunk-size must be positive and finite, got %v", chunkSize)
		}
		mode, err := sceneperf.ParsePartitionMode(modeStr)
		if err != nil {
			return clicore.Usagef("-mode: %v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if strings.TrimSpace(outDir) == "" {
			outDir = filepath.Join("out", stem+"-chunks")
		}

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc := PartitionResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "partition", Diagnostics: ds},
			Input:      inPath,
			OutDir:     outDir,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		chunks, manifest, err := sceneperf.PartitionBuilt(sc.Built, sceneperf.PartitionOptions{
			ChunkSize: chunkSize,
			Mode:      mode,
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for i, ch := range chunks {
			dest := filepath.Join(outDir, ch.Info.File)
			glbBytes, _, err := sceneexportglb.ExportGLB(ch.Built, nil)
			if err != nil {
				return fmt.Errorf("partition export %s: %w", ch.Info.ID, err)
			}
			if err := WriteBytesAtomic(dest, glbBytes); err != nil {
				return err
			}
			manifest.Chunks[i].Bytes = len(glbBytes)
		}

		manifestPath := filepath.Join(outDir, "chunks.json")
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(manifest); err != nil {
			return err
		}
		if err := WriteBytesAtomic(manifestPath, buf.Bytes()); err != nil {
			return err
		}

		doc.Manifest = manifestPath
		doc.PartitionManifest = manifest
		if !asJSON {
			for _, ch := range manifest.Chunks {
				fmt.Fprintf(a.Stdout, "%s (%d tris, %d verts, %d draw calls, %d neighbors, %d bytes)\n",
					filepath.Join(outDir, ch.File), ch.Triangles, ch.Vertices, ch.DrawCalls, len(ch.Neighbors), ch.Bytes)
			}
			fmt.Fprintf(a.Stdout, "partitioned %d chunk(s) (%s, size %.4g, %d tris) -> %s\n",
				manifest.ChunkCount, manifest.Mode, manifest.ChunkSize, manifest.TotalTriangles, manifestPath)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
