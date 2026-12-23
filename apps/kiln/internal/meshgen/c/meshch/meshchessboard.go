package meshch

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshchessboardCommand = &clikit.Command{
	Name:    "meshchessboard",
	Summary: "Generate procedural Staunton, parlor table, marble, holo, and medieval chessboard and chess set GLBs",
	Define:  mchbDefine,
}

type mchbResult struct {
	clikit.Result
	authormeshchest.MeshChessboardReport
}

func mchbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authormeshchest.DefaultMeshChessboardOptions()
	var (
		outPath          string
		preset           string
		boardSize        float64
		height           float64
		pieceScale       float64
		pieces           bool
		clock            bool
		segments         int
		seed             int64
		lightSquareColor string
		darkSquareColor  string
		frameColor       string
		lightPieceColor  string
		darkPieceColor   string
		asJSON           bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "preset", defaults.Preset, "chessboard `preset`: staunton, table, marble, holo, or medieval")
	fs.Float64Var(&boardSize, "board-size", defaults.BoardSize, "playing grid width or circular diameter in meters (> 0)")
	fs.Float64Var(&height, "height", defaults.Height, "board or table surface `height` in meters (0 = preset default)")
	fs.Float64Var(&pieceScale, "piece-scale", defaults.PieceScale, "chess piece size `scale` multiplier (> 0)")
	fs.BoolVar(&pieces, "pieces", defaults.Pieces, "populate the board with all 32 sculpted chess pieces")
	fs.BoolVar(&clock, "clock", defaults.Clock, "add an analog dual-dial chess clock or holo turn timer")
	fs.IntVar(&segments, "segments", defaults.Segments, "radial lathe `segments` (8..64)")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for subtle piece placement variation")
	fs.StringVar(&lightSquareColor, "light-square-color", defaults.LightSquareColor, "light square `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&darkSquareColor, "dark-square-color", defaults.DarkSquareColor, "dark square `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&frameColor, "frame-color", defaults.FrameColor, "board frame or pedestal `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&lightPieceColor, "light-piece-color", defaults.LightPieceColor, "light chess pieces `color` in #RRGGBB hex (empty = preset default)")
	fs.StringVar(&darkPieceColor, "dark-piece-color", defaults.DarkPieceColor, "dark chess pieces `color` in #RRGGBB hex (empty = preset default)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh chessboard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh chessboard needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "staunton", "table", "marble", "holo", "medieval":
		default:
			return clikit.Usagef("-preset must be staunton, table, marble, holo, or medieval, got %q", preset)
		}

		if math.IsNaN(boardSize) || math.IsInf(boardSize, 0) || boardSize <= 0 {
			return clikit.Usagef("-board-size must be finite and > 0, got %v", boardSize)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if math.IsNaN(pieceScale) || math.IsInf(pieceScale, 0) || pieceScale <= 0 {
			return clikit.Usagef("-piece-scale must be finite and > 0, got %v", pieceScale)
		}
		if segments < 8 || segments > 64 {
			return clikit.Usagef("-segments must be in [8, 64], got %d", segments)
		}

		opts := authormeshchest.MeshChessboardOptions{
			Preset:           preset,
			BoardSize:        boardSize,
			Height:           height,
			PieceScale:       pieceScale,
			Pieces:           pieces,
			Clock:            clock,
			Segments:         segments,
			Seed:             seed,
			LightSquareColor: lightSquareColor,
			DarkSquareColor:  darkSquareColor,
			FrameColor:       frameColor,
			LightPieceColor:  lightPieceColor,
			DarkPieceColor:   darkPieceColor,
		}

		rep, err := authormeshchest.WriteMeshChessboardGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchbResult{
			Result:               clikit.Result{Version: clikit.JSONVersion, Command: "meshchessboard"},
			MeshChessboardReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, boardSize=%.2f, height=%.3f, pieceScale=%.2f, pieces=%t, clock=%t, segments=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.BoardSize, rep.Height, rep.PieceScale, rep.Pieces, rep.Clock, rep.Segments, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
