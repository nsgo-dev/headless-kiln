package sceneface

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// RepackGLBLODs gives the coarser levels of glb, a file written from what UnpackGLBLODs loaded, their names back and, when the chains were MSFT_lod alternates, makes them alternates again with their screen coverage (WriteGLBMSFTLOD). Without chains it returns glb unchanged.
func RepackGLBLODs(glb []byte, c scenelod.GLBLODChains) ([]byte, scenelod.GLBLODReport, error) {
	var none scenelod.GLBLODReport
	if len(c.Bases) == 0 {
		return glb, none, nil
	}
	doc, bin, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil, none, fmt.Errorf("lod repack: %w", err)
	}
	for _, key := range []string{"nodes", "meshes"} {
		raw, ok := doc[key]
		if !ok {
			continue
		}
		var objs []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &objs); err != nil {
			return nil, none, fmt.Errorf("lod repack: %s: %w", key, err)
		}
		for _, o := range objs {
			var name string
			if raw, ok := o["name"]; !ok || json.Unmarshal(raw, &name) != nil || !strings.Contains(name, scenelod.LodLevelMark) {
				continue
			}
			if o["name"], err = json.Marshal(strings.ReplaceAll(name, scenelod.LodLevelMark, "")); err != nil {
				return nil, none, err
			}
		}
		if doc[key], err = json.Marshal(objs); err != nil {
			return nil, none, err
		}
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, none, err
	}
	out := scenecore1.PackGLB(jb, bin)
	if !c.MSFT || c.Levels < 2 {
		return out, none, nil
	}
	return WriteGLBMSFTLOD(out, c.Bases, c.Levels, c.Coverage)
}
