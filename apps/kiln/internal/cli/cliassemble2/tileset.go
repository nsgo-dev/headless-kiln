package cliassemble2

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// renderTilesetTile builds one tile from its placements of pieces, a kit's base pieces as one frame shows them (TilesetKit.Pieces), and renders it through cam under the studio rig every tile shares.
func (a *App) RenderTilesetTile(pieces [4][]scenemodel.Part, ps []tileset.Placement, cellMetres float64, workDir string, c *clicore.Common, cam *scene3d.Camera, preset string, studioRotate float64) (*image.RGBA, error) {
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("tile")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "tile"}
	materials := map[[2]uint32]uint32{}
	for _, pl := range ps {
		parts, err := clibakemaps.TilesetPlace(pieces[pl.Piece], pl, cellMetres)
		if err != nil {
			return nil, err
		}
		for _, p := range parts {
			key := [2]uint32{uint32(pl.Piece), p.MaterialID}
			id, ok := materials[key]
			if !ok {
				id = uint32(len(materials))
				materials[key] = id
			}
			p.MaterialID = id
			p.MeshID = uint32(len(d.Parts))
			d.Parts = append(d.Parts, p)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, c.Size.W, c.Size.H))
	if len(d.Parts) == 0 {
		return img, nil
	}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}, Meshes: len(d.Parts), Materials: len(materials)}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"tile": n}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		return nil, err
	}
	// The scene loader checks a model file on disk, so the tile goes through a file in the run's work directory.
	path := filepath.Join(workDir, "tile.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		return nil, err
	}
	sc, ds, _, err := clibakemaps.LoadBakeInput(path)
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("the composed tile did not load: %v", ds)
	}
	scenecore7.ApplyStudioLightingWith(sc.Built, scenecore3.StudioOptions{Preset: preset, RotateDeg: studioRotate})
	opts := c.RenderOptions()
	opts.Shading = rendercore.ShadingLit
	opts.Transparent = true
	sess, err := renderanime.NewSession(sc.Built, opts)
	if err != nil {
		return nil, err
	}
	wasUnpinned := c.Pinned == nil
	c.PinDevice(sess.DeviceInfo())
	if wasUnpinned {
		a.WarnDevice(*c.Pinned)
	}
	raw, _, ferr := sess.Frame(cam)
	if closeErr := sess.Close(); closeErr != nil && ferr == nil {
		ferr = closeErr
	}
	if errors.Is(ferr, rendercore.ErrEmptyRender) {
		return img, nil
	}
	if ferr != nil {
		return nil, ferr
	}
	return raw, nil
}
