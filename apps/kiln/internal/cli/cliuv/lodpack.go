package cliuv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	lodpackDefaultLODs     = 3
	lodpackMaxLODs         = 8
	lodpackDefaultMaxHulls = 4
	lodpackDefaultBudget   = scenepreflight.PlatformNSGo
)

var LodpackCommand = &cliassemble2.Command{
	Name:    "lodpack",
	Args:    "<model" + clicore.ModelArgExts + "|scene.yaml>",
	Summary: "Package a game-engine asset shipping bundle with repaired LODs, physics collider, 2D icon and asset.json manifest; for the LOD chain alone, with far cards, skeleton and material LODs, use kiln lodgen, and for one .glb holding every level, kiln mesh -lods",
	Define:  defineLODPack,
}

type lodpackBounds struct {
	Min    [3]float64 `json:"min"`
	Max    [3]float64 `json:"max"`
	Size   [3]float64 `json:"size"`
	Center [3]float64 `json:"center"`
}

type lodpackSphere struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

type lodpackRepairSummary struct {
	Enabled               bool `json:"enabled"`
	WeldedVertices        int  `json:"weldedVertices"`
	DegenerateRemoved     int  `json:"degenerateRemoved"`
	DuplicateFacesRemoved int  `json:"duplicateFacesRemoved"`
	HolesFilled           int  `json:"holesFilled"`
	FlippedFaces          int  `json:"flippedFaces"`
	HardEdgesSplit        int  `json:"hardEdgesSplit"`
}

type lodpackLODEntry struct {
	Level int     `json:"level"`
	File  string  `json:"file"`
	Bytes int     `json:"bytes"`
	Ratio float64 `json:"ratio"`
	// TargetTriangles is what Ratio asks of LOD0's triangles, and RatioReached the share of them the level kept.
	TargetTriangles int     `json:"targetTriangles"`
	RatioReached    float64 `json:"ratioReached"`
	Triangles       int     `json:"triangles"`
	Vertices        int     `json:"vertices"`
	ACMR            float64 `json:"acmr"`
	ATVR            float64 `json:"atvr"`
	MaxError        float64 `json:"maxError"`
	MeanError       float64 `json:"meanError"`
	ScreenSize      float64 `json:"screenSize"`
}

type lodpackColliderInfo struct {
	File                      string  `json:"file"`
	Mode                      string  `json:"mode"`
	Bytes                     int     `json:"bytes"`
	HullCount                 int     `json:"hullCount"`
	TotalVertices             int     `json:"totalVertices"`
	TotalTriangles            int     `json:"totalTriangles"`
	TotalVolume               float64 `json:"totalVolume"`
	SingleHullVolume          float64 `json:"singleHullVolume"`
	ConcavityImprovementRatio float64 `json:"concavityImprovementRatio"`
}

type lodpackIconInfo struct {
	File      string  `json:"file"`
	Size      int     `json:"size"`
	FillRatio float64 `json:"fillRatio"`
	PixelHash string  `json:"pixelHash"`
}

type lodpackBudgetLimits struct {
	MaxTriangles int
	MaxVertices  int
	MaxMaterials int
	MaxHulls     int
}

type lodpackBudgetReport struct {
	Profile         string   `json:"profile"`
	Passed          bool     `json:"passed"`
	MaxTriangles    int      `json:"maxTriangles"`
	ActualTriangles int      `json:"actualTriangles"`
	MaxVertices     int      `json:"maxVertices"`
	ActualVertices  int      `json:"actualVertices"`
	MaxMaterials    int      `json:"maxMaterials"`
	ActualMaterials int      `json:"actualMaterials"`
	MaxHulls        int      `json:"maxHulls"`
	ActualHulls     int      `json:"actualHulls"`
	Violations      []string `json:"violations,omitempty"`
}

type LodpackManifest struct {
	Version        int                   `json:"version"`
	Name           string                `json:"name"`
	Source         string                `json:"source"`
	SourceHash     string                `json:"sourceHash"`
	GOARCH         string                `json:"goarch"`
	Bounds         lodpackBounds         `json:"bounds"`
	BoundingSphere lodpackSphere         `json:"boundingSphere"`
	Materials      []string              `json:"materials"`
	Repair         *lodpackRepairSummary `json:"repair,omitempty"`
	LODs           []lodpackLODEntry     `json:"lods"`
	Collider       *lodpackColliderInfo  `json:"collider,omitempty"`
	Icon           *lodpackIconInfo      `json:"icon,omitempty"`
	Budget         lodpackBudgetReport   `json:"budget"`
}

type LodpackResult struct {
	clicore.JSONResult
	Input    string           `json:"input"`
	OutDir   string           `json:"outDir"`
	Manifest string           `json:"manifest"`
	Asset    *LodpackManifest `json:"asset,omitempty"`
}

func defineLODPack(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir      string
		assetName   string
		lods        int
		ratiosSpec  string
		colliderStr string
		maxHulls    int
		repair      bool
		fillHoles   bool
		iconSize    int
		skipIcon    bool
		keepHidden  bool
		budgetStr   string
		asJSON      bool
	)

	fs.StringVar(&outDir, "out-dir", "", "output bundle `directory` for mesh_lod*.glb, collider.glb, icon.png and asset.json (default out/<name>-bundle)")
	fs.StringVar(&assetName, "name", "", "logical asset `name` recorded in asset.json and collider node prefixes (default input file stem)")
	fs.IntVar(&lods, "lods", lodpackDefaultLODs, fmt.Sprintf("number of LOD levels `N` to generate (1-%d); ignored when -ratios is set", lodpackMaxLODs))
	fs.StringVar(&ratiosSpec, "ratios", "", "explicit comma-separated decreasing triangle `ratios` in (0, 1], such as 1.0,0.5,0.25")
	fs.StringVar(&colliderStr, "collider", string(authormeshchest.ProxyModeVHACD), "physics collider `mode`: vhacd, boxes, capsules or none")
	fs.IntVar(&maxHulls, "max-hulls", lodpackDefaultMaxHulls, fmt.Sprintf("maximum number of compound physics colliders `N` (1-%d)", authormeshchest.MaxProxyHulls))
	fs.BoolVar(&repair, "repair", true, "run mesh hygiene (vertex welding, degenerate/duplicate removal, outward normals and face-weighted normals) before LOD generation")
	fs.BoolVar(&fillHoles, "fill-holes", false, "let -repair also cap open boundary edge loops, which adds triangles to every level; the borders between materials are no holes")
	fs.IntVar(&iconSize, "icon-size", clicore.IconDefaultSize, fmt.Sprintf("square icon width and height in `pixels` for icon.png (%d-%d)", clicore.IconMinSize, clicore.IconMaxSize))
	fs.BoolVar(&keepHidden, "keep-hidden", false, "keep the separate shells nothing outside the model sees, such as washers under bolt heads, which the coarser levels leave out; a scene whose camera goes inside may need them")
	fs.BoolVar(&skipIcon, "skip-icon", false, "omit rendering icon.png")
	fs.StringVar(&budgetStr, "budget", string(lodpackDefaultBudget), "platform budget `preset` LOD0 is held to, the triangles, vertices and materials of kiln check -budget: "+scenepreflight.PlatformProfileNames())
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("lodpack takes one model or scene file, got %d arguments", len(args))
		}
		if lods < 1 || lods > lodpackMaxLODs {
			return clicore.Usagef("-lods must be between 1 and %d, got %d", lodpackMaxLODs, lods)
		}
		if maxHulls < 1 || maxHulls > authormeshchest.MaxProxyHulls {
			return clicore.Usagef("-max-hulls must be between 1 and %d, got %d", authormeshchest.MaxProxyHulls, maxHulls)
		}
		if iconSize < clicore.IconMinSize || iconSize > clicore.IconMaxSize {
			return clicore.Usagef("-icon-size must be between %d and %d, got %d", clicore.IconMinSize, clicore.IconMaxSize, iconSize)
		}

		if fillHoles && !repair {
			return clicore.Usagef("-fill-holes needs -repair")
		}

		lodsFlagSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lods" {
				lodsFlagSet = true
			}
		})

		var ratios []float64
		if strings.TrimSpace(ratiosSpec) != "" {
			var err error
			ratios, err = parseLODGenRatios(ratiosSpec)
			if err != nil {
				return err
			}
			if lodsFlagSet && len(ratios) != lods {
				return clicore.Usagef("-lods %d disagrees with -ratios count %d", lods, len(ratios))
			}
		} else {
			ratios = defaultLODPackRatios(lods)
		}

		colliderMode, colliderEnabled, err := parseLODPackColliderMode(colliderStr)
		if err != nil {
			return err
		}

		budgetProfile, budgetLimits, err := parseLODPackBudget(budgetStr)
		if err != nil {
			return err
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if strings.TrimSpace(assetName) == "" {
			assetName = stem
		}
		if outDir == "" {
			outDir = filepath.Join("out", assetName+"-bundle")
		}

		doc := LodpackResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "lodpack", Diagnostics: []diag.Diagnostic{}},
			Input:      inPath,
			OutDir:     outDir,
		}

		srcBytes, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(srcBytes)
		sourceHash := "sha256:" + hex.EncodeToString(sum[:])

		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			diag.Sort(doc.Diagnostics)
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}

		// Stage 1: Mesh hygiene on LOD0 source geometry.
		var repairSummary *lodpackRepairSummary
		if repair {
			// The repair would cut the triangles without area out of a closed surface, so those are joined with their neighbours before it.
			clean, err := authornormal.CleanBuiltMesh(sc.Built, authornormal.MeshCleanOptions{
				WeldLater:        authormeshchair.DefaultSeamWeldEpsilon,
				UVEps:            authornormal.DefaultMeshCleanUVEps,
				NormalAngleDeg:   180,
				RemoveDegenerate: true,
				MinArea:          authornormal.DefaultMeshCleanMinArea,
			})
			if err != nil {
				return fmt.Errorf("mesh repair: %w", err)
			}
			rep, err := authorseamrepair.RepairBuiltSeams(sc.Built, authormeshchair.SeamRepairOptions{
				Weld:            true,
				WeldEpsilon:     authormeshchair.DefaultSeamWeldEpsilon,
				KeepUVSeams:     true,
				Clean:           true,
				CleanAreaEps:    math.SmallestNonzeroFloat64,
				FillHoles:       fillHoles,
				MaxHoleEdges:    authormeshchair.DefaultSeamMaxHoleEdges,
				RecalcNormals:   true,
				WeightedNormals: true,
				HardAngleDeg:    authormeshchair.DefaultSeamHardAngleDeg,
				WeightMode:      authormeshchair.SeamWeightArea,
				WeightPower:     authormeshchair.DefaultSeamWeightPower,
			})
			if err != nil {
				return fmt.Errorf("mesh repair: %w", err)
			}
			repairSummary = &lodpackRepairSummary{
				Enabled:               true,
				WeldedVertices:        rep.WeldedVertices,
				DegenerateRemoved:     clean.DegenerateRemoved + rep.DegenerateRemoved,
				DuplicateFacesRemoved: rep.DuplicateFacesRemoved,
				HolesFilled:           rep.HolesFilled,
				FlippedFaces:          rep.FlippedFaces,
				HardEdgesSplit:        rep.HardEdgesSplit,
			}
		}

		// Extract animations once before LOD export.
		var modelAnims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(sc.Built, 30)
		for _, mc := range clips {
			modelAnims = append(modelAnims, mc.Animation)
		}

		doc.Diagnostics = append(doc.Diagnostics, scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "the mesh repair of lodpack")...)

		// Stage 2: Build and export calibrated multi-LOD chain.
		chain, err := scenemeshops.BuildLODChain(context.Background(), sc.Built, scenelod.LODGenOptions{
			Ratios:              ratios,
			KeepHidden:          keepHidden,
			CacheSize:           scenemesh.DefaultOptimizeCacheSize,
			PixelErrorTolerance: scenelod.DefaultLODPixelError,
		})
		if err != nil {
			return err
		}

		scenemeshops.MeasureLODThinning(sc.Built, chain, scenelod.DefaultLODPixelError, scenelod.DefaultLODReferenceHeight)
		reports := make([]scenelod.LODGenLevelReport, len(chain.Levels))
		for i, lv := range chain.Levels {
			reports[i] = lv.Report
			if d := climesh.DecimationMissed(inPath, fmt.Sprintf("LOD%d", lv.Report.Level), lv.Report.Triangles, lv.Report.TargetTriangles, false, 0); d != nil {
				d.Fix = fmt.Sprintf("end -ratios at a finer level, merge or drop small pieces, or try kiln meshdecimate -target-tris %d for the level, which takes some models of hard-edged pieces further", lv.Report.TargetTriangles)
				doc.Diagnostics = append(doc.Diagnostics, *d)
			}
			if d := lodgenThin(inPath, lv.Report); d != nil {
				d.Fix = fmt.Sprintf("give the level more triangles than ratio %g in -ratios, or end the chain before it; kiln lodgen -far-lod cross draws what lies beyond as cards", lv.Report.Ratio)
				doc.Diagnostics = append(doc.Diagnostics, *d)
			}
		}
		doc.Diagnostics = append(doc.Diagnostics, lodgenClose(inPath, reports)...)

		lodEntries := make([]lodpackLODEntry, len(chain.Levels))
		for i, lv := range chain.Levels {
			glbBytes, err := scenelodgen.ExportLODLevelGLB(sc.Built, lv, modelAnims)
			if err != nil {
				return fmt.Errorf("export LOD%d: %w", i, err)
			}
			fileName := fmt.Sprintf("mesh_lod%d.glb", i)
			levelPath := filepath.Join(outDir, fileName)
			if err := mediaexr.WriteFile(levelPath, glbBytes); err != nil {
				return err
			}
			lodEntries[i] = lodpackLODEntry{
				Level:           lv.Report.Level,
				File:            fileName,
				Bytes:           len(glbBytes),
				Ratio:           lv.Report.Ratio,
				TargetTriangles: lv.Report.TargetTriangles,
				RatioReached:    lv.Report.RatioReached,
				Triangles:       lv.Report.Triangles,
				Vertices:        lv.Report.Vertices,
				ACMR:            lv.Report.ACMR,
				ATVR:            lv.Report.ATVR,
				MaxError:        lv.Report.MaxError,
				MeanError:       lv.Report.MeanError,
				ScreenSize:      lv.Report.ScreenSize,
			}
		}

		// Collect world bounds and material list from the repaired asset.
		bounds := lodpackBounds{}
		sphere := lodpackSphere{Radius: round6(chain.BoundingSphereRadius)}
		if aabb, ok, err := scenecore8.TargetBounds(sc.Built, ""); err == nil && ok {
			bounds = lodpackBoundsFromAABB(aabb)
			sphere.Center = bounds.Center
		}
		materials := collectMaterialNames(sc)

		// Stage 3: Physics collider proxy.
		var colliderInfo *lodpackColliderInfo
		if colliderEnabled {
			proxyManifest, err := authormeshchest.BakePhysicsProxy(sc, authormeshchest.ProxyOptions{
				Mode:         colliderMode,
				MaxHulls:     maxHulls,
				MaxHullVerts: authormeshchest.DefaultProxyMaxHullVerts,
				Concavity:    authormeshchest.DefaultProxyConcavity,
				Resolution:   authormeshchest.DefaultProxyResolution,
				Prefix:       authormeshchest.DefaultProxyPrefix,
				BaseName:     assetName,
			})
			if err != nil {
				return fmt.Errorf("physics collider: %w", err)
			}
			colliderGLB, err := authormeshchest.EncodePhysicsProxyGLB(proxyManifest)
			if err != nil {
				return fmt.Errorf("encode collider glb: %w", err)
			}
			colliderPath := filepath.Join(outDir, "collider.glb")
			if err := mediaexr.WriteFile(colliderPath, colliderGLB); err != nil {
				return err
			}
			colliderInfo = &lodpackColliderInfo{
				File:                      "collider.glb",
				Mode:                      string(proxyManifest.Mode),
				Bytes:                     len(colliderGLB),
				HullCount:                 proxyManifest.HullCount,
				TotalVertices:             proxyManifest.TotalVertices,
				TotalTriangles:            proxyManifest.TotalTriangles,
				TotalVolume:               proxyManifest.TotalColliderVolume,
				SingleHullVolume:          proxyManifest.SingleHullVolume,
				ConcavityImprovementRatio: proxyManifest.ConcavityImprovementRatio,
			}
		}

		// Stage 4: Deterministic CPU-rendered 2D inventory/browser icon.
		var iconInfo *lodpackIconInfo
		if !skipIcon {
			lod0Path := filepath.Join(outDir, lodEntries[0].File)
			iconPath := filepath.Join(outDir, "icon.png")
			c := &clicore.Common{
				Size:     clicore.Size{W: iconSize, H: iconSize},
				Ss:       1,
				Msaa:     0,
				Fxaa:     "auto",
				FxaaMode: rendercore.FXAAAuto,
				Device:   rendercore.DeviceCPU,
				Json:     asJSON,
				Renders:  true,
			}
			iconOpts := mediatexdelight.IconOptions{
				Size:   iconSize,
				Trim:   true,
				Pad:    0.12,
				Rarity: mediatexdelight.IconRarityNone,
			}
			entry, iconDS, _, err := a.BakeOneIcon(lod0Path, iconPath, c, "", nil, nil, scenecore3.StudioPresetProduct, 0, 35, 20, 0, 35, iconOpts)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, iconDS...)
			if diag.HasErrors(iconDS) {
				diag.Sort(doc.Diagnostics)
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			iconInfo = &lodpackIconInfo{
				File:      "icon.png",
				Size:      entry.Size,
				FillRatio: entry.FillRatio,
				PixelHash: entry.PixelHash,
			}
		}

		// Stage 5: Evaluate budget and write asset.json shipping manifest.
		actualHulls := 0
		if colliderInfo != nil {
			actualHulls = colliderInfo.HullCount
		}
		budgetReport := evaluateLODPackBudget(budgetProfile, budgetLimits, lodEntries[0].Triangles, lodEntries[0].Vertices, len(materials), actualHulls)

		manifest := &LodpackManifest{
			Version:        clicore.JsonVersion,
			Name:           assetName,
			Source:         filepath.Base(inPath),
			SourceHash:     sourceHash,
			GOARCH:         runtime.GOARCH,
			Bounds:         bounds,
			BoundingSphere: sphere,
			Materials:      materials,
			Repair:         repairSummary,
			LODs:           lodEntries,
			Collider:       colliderInfo,
			Icon:           iconInfo,
			Budget:         budgetReport,
		}
		manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return fmt.Errorf("encode asset.json: %w", err)
		}
		manifestPath := filepath.Join(outDir, "asset.json")
		if err := mediaexr.WriteFile(manifestPath, append(manifestBytes, '\n')); err != nil {
			return err
		}

		doc.Manifest = manifestPath
		doc.Asset = manifest
		diag.Sort(doc.Diagnostics)

		if !asJSON {
			verdict := "PASS"
			if !budgetReport.Passed {
				verdict = "FAIL"
			}
			fmt.Fprintf(a.Stdout, "lodpack %s -> %s (budget %s: %s)\n", assetName, outDir, budgetReport.Profile, verdict)
			for _, lv := range lodEntries {
				reached := ""
				if climesh.MissedTarget(lv.Triangles, lv.TargetTriangles) {
					reached = fmt.Sprintf(", reached %.2f", lv.RatioReached)
				}
				fmt.Fprintf(a.Stdout, "  %s (ratio %.2f%s): %d tris, %d verts, screenSize %.4f\n",
					lv.File, lv.Ratio, reached, lv.Triangles, lv.Vertices, lv.ScreenSize)
			}
			if colliderInfo != nil {
				fmt.Fprintf(a.Stdout, "  %s (%s): %d hull(s), %d tris, volume %.4g\n",
					colliderInfo.File, colliderInfo.Mode, colliderInfo.HullCount, colliderInfo.TotalTriangles, colliderInfo.TotalVolume)
			}
			if iconInfo != nil {
				fmt.Fprintf(a.Stdout, "  %s (%dx%d, fill %.2f)\n", iconInfo.File, iconInfo.Size, iconInfo.Size, iconInfo.FillRatio)
			}
			for _, v := range budgetReport.Violations {
				fmt.Fprintf(a.Stdout, "  budget violation: %s\n", v)
			}
			fmt.Fprintf(a.Stdout, "  %s\n", manifestPath)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func defaultLODPackRatios(n int) []float64 {
	ratios := make([]float64, n)
	for i := 0; i < n; i++ {
		ratios[i] = math.Pow(0.5, float64(i))
	}
	return ratios
}

func parseLODPackColliderMode(s string) (authormeshchest.ProxyMode, bool, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if norm == "none" {
		return "", false, nil
	}
	mode, err := authormeshchest.ParseProxyMode(norm)
	if err != nil {
		return "", false, clicore.Usagef("-collider: unknown mode %q (want vhacd, boxes, capsules or none)", s)
	}
	return mode, true, nil
}

// lodpackHullBudget is the most collider hulls each platform profile allows. The shared platform budget (scenepreflight.PlatformBudgetFor) has no collider limit, so lodpack keeps this one of its own.
var lodpackHullBudget = map[scenepreflight.PlatformProfile]int{
	scenepreflight.PlatformMobile:  4,
	scenepreflight.PlatformVR:      4,
	scenepreflight.PlatformWeb:     8,
	scenepreflight.PlatformNSGo:    8,
	scenepreflight.PlatformDesktop: 16,
	scenepreflight.PlatformConsole: 16,
	scenepreflight.PlatformHero:    16,
}

// lodpackRetiredBudgets maps the profiles lodpack had of its own before it read the shared platform budget to the profile closest to each.
var lodpackRetiredBudgets = map[string]scenepreflight.PlatformProfile{"indie": scenepreflight.PlatformNSGo, "aaa": scenepreflight.PlatformDesktop}

// parseLODPackBudget returns the limits of the platform profile s from the table kiln check -budget reads, with the vertex cap of twice the triangles check -budget also holds a model to.
func parseLODPackBudget(s string) (string, lodpackBudgetLimits, error) {
	if to, ok := lodpackRetiredBudgets[strings.ToLower(strings.TrimSpace(s))]; ok {
		return "", lodpackBudgetLimits{}, clicore.Usagef("-budget %s is now -budget %s, a platform budget of kiln check -budget", s, to)
	}
	pb, err := scenepreflight.PlatformBudgetFor(scenepreflight.PlatformProfile(s))
	if err != nil {
		return "", lodpackBudgetLimits{}, clicore.Usagef("-budget: %v", err)
	}
	return string(pb.Profile), lodpackBudgetLimits{MaxTriangles: pb.MaxTriangles, MaxVertices: 2 * pb.MaxTriangles, MaxMaterials: pb.MaxMaterials, MaxHulls: lodpackHullBudget[pb.Profile]}, nil
}

func evaluateLODPackBudget(profile string, limits lodpackBudgetLimits, tris, verts, mats, hulls int) lodpackBudgetReport {
	rep := lodpackBudgetReport{
		Profile:         profile,
		Passed:          true,
		MaxTriangles:    limits.MaxTriangles,
		ActualTriangles: tris,
		MaxVertices:     limits.MaxVertices,
		ActualVertices:  verts,
		MaxMaterials:    limits.MaxMaterials,
		ActualMaterials: mats,
		MaxHulls:        limits.MaxHulls,
		ActualHulls:     hulls,
	}
	if tris > limits.MaxTriangles {
		rep.Violations = append(rep.Violations, fmt.Sprintf("LOD0 triangles %d exceeds %s limit %d", tris, profile, limits.MaxTriangles))
	}
	if verts > limits.MaxVertices {
		rep.Violations = append(rep.Violations, fmt.Sprintf("LOD0 vertices %d exceeds %s limit %d", verts, profile, limits.MaxVertices))
	}
	if mats > limits.MaxMaterials {
		rep.Violations = append(rep.Violations, fmt.Sprintf("materials %d exceeds %s limit %d", mats, profile, limits.MaxMaterials))
	}
	if hulls > limits.MaxHulls {
		rep.Violations = append(rep.Violations, fmt.Sprintf("collider hulls %d exceeds %s limit %d", hulls, profile, limits.MaxHulls))
	}
	rep.Passed = len(rep.Violations) == 0
	return rep
}

func lodpackBoundsFromAABB(aabb math3d.AABB) lodpackBounds {
	c := aabb.Center()
	sz := aabb.Size()
	return lodpackBounds{
		Min:    [3]float64{round6(float64(aabb.Min.X)), round6(float64(aabb.Min.Y)), round6(float64(aabb.Min.Z))},
		Max:    [3]float64{round6(float64(aabb.Max.X)), round6(float64(aabb.Max.Y)), round6(float64(aabb.Max.Z))},
		Size:   [3]float64{round6(float64(sz.X)), round6(float64(sz.Y)), round6(float64(sz.Z))},
		Center: [3]float64{round6(float64(c.X)), round6(float64(c.Y)), round6(float64(c.Z))},
	}
}

func collectMaterialNames(sc *sceneclothedit1.Scene) []string {
	if sc == nil || sc.Built == nil {
		return []string{}
	}
	matNames := sceneobject.MaterialNames(sc)
	seen := make(map[string]bool)
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || !d.Node.Visible {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			name := strings.TrimSpace(p.Material.Name)
			if name == "" && sc.MaterialNames != nil {
				name = strings.TrimSpace(sc.MaterialNames[p.MaterialID])
			}
			if name == "" && matNames != nil {
				name = strings.TrimSpace(matNames[p.MaterialID])
			}
			if name == "" {
				name = fmt.Sprintf("material_%d", p.MaterialID)
			}
			seen[name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func round6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
