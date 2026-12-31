package cligen

import (
	"context"
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
)

// TexturedReport is the textured object -textured adds to a mesh generator's -json document.
type TexturedReport struct {
	Surfaces []scenesurface.Slot `json:"surfaces"`
	Bytes    int                 `json:"bytes"`
}

// textured gives the model the maps kiln texture -auto would.
var textured = finish{
	flag:  "textured",
	usage: "give the .glb's plain materials the grain, weave and other detail of what they stand for, as kiln texture -auto does",
	run: func(file string) (any, string, error) {
		rep, err := dressFile(file)
		if err != nil {
			return nil, "", err
		}
		var kinds []string
		for _, s := range rep.Surfaces {
			kinds = append(kinds, s.Material+" "+string(s.Surface))
		}
		return rep, fmt.Sprintf("%s, %d bytes", strings.Join(kinds, ", "), rep.Bytes), nil
	},
}

// dressFile gives the untextured materials of the .glb file maps that suit them and writes it back, with its animations.
func dressFile(file string) (*TexturedReport, error) {
	sc, ds, err := climesh.LoadMeshInput(file)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.Severity == diag.Error {
			return nil, fmt.Errorf("%s: %s", file, d.Message)
		}
	}
	res, err := scenesurface.Dress(context.Background(), sc.Built, scenesurface.Options{Strength: 1}, func(p *scenemodel.Part) string { return sceneexportmesh.MaterialName(p, nil) })
	if err != nil {
		return nil, err
	}
	raw, err := sceneexportglb.EncodeGLBFull(sc.Built, scenefbx.ModelAnimations(sc.Built))
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(file, raw); err != nil {
		return nil, err
	}
	return &TexturedReport{Surfaces: res.Slots, Bytes: len(raw)}, nil
}
