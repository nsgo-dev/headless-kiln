package scenefbximport

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// ConvertFBX converts a binary FBX file to a GLB, as ReadFBX reads it; fsys and dir locate the texture files it names, as for ReadFBX.
func ConvertFBX(data []byte, fsys fs.FS, dir string) ([]byte, scenefbx.FBXReport, error) {
	b, anims, rep, err := scenefbx.ReadFBX(data, fsys, dir)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the FBX as GLB: %w", err)
	}
	return glb, rep, nil
}

// FBXModelFS returns fsys with the FBX file name converted to a GLB served beside it under the returned name (name with .glb appended), so the scene loader reads it as any .glb; for any other file it returns fsys and name unchanged.
func FBXModelFS(fsys fs.FS, name string) (fs.FS, string, *scenefbx.FBXReport, error) {
	if !strings.EqualFold(path.Ext(name), ".fbx") {
		return fsys, name, nil, nil
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, "", nil, err
	}
	glb, rep, err := ConvertFBX(data, fsys, path.Dir(name))
	if err != nil {
		return nil, "", &rep, fmt.Errorf("%s: %w", name, err)
	}
	out := name + ".glb"
	return scenelod.ReplaceFS(fsys, map[string][]byte{out: glb}), out, &rep, nil
}
