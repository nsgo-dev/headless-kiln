package climesh

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// EdgeMarksNone is the -edge-marks value that ignores the input's sidecar.
const EdgeMarksNone = "none"

// DefineEdgeMarks adds the -edge-marks flag that `kiln subdiv`, `kiln bevel`, `kiln edgesplit` and `kiln edgemark` read edge marks from.
func DefineEdgeMarks(fs *flag.FlagSet) *string {
	return fs.String("edge-marks", "", "edge marks sidecar `file` to read (default <input>"+edgemarks.Suffix+" when it exists, else a .blend input's own marks; none reads none); the marks carried onto the output go to <output>"+edgemarks.Suffix)
}

// LoadEdgeMarks reads the edge marks the -edge-marks value flagVal names for the model at inPath: the sidecar beside it when flagVal is empty (for a .blend file without one, the creases, bevel weights and sharp edges it holds), none for EdgeMarksNone, or the named file, which must exist. ok reports whether a sidecar was read, so the command writes one beside its output.
func LoadEdgeMarks(flagVal, inPath string) (marks []edgemarks.Edge, ok bool, err error) {
	switch flagVal {
	case EdgeMarksNone:
		return nil, false, nil
	case "":
		f, err := edgemarks.ReadIfExists(edgemarks.Path(inPath))
		if err != nil {
			return nil, false, err
		}
		if f == nil && IsBlend(inPath) {
			// A .blend file carries its own marks, which its conversion names as the GLB places its edges.
			_, rep, err := ConvertBlendFile(inPath, sceneimport.BlendOptions{})
			if err != nil || len(rep.EdgeMarks) == 0 {
				return nil, false, err
			}
			return rep.EdgeMarks, true, nil
		}
		if f == nil {
			return nil, false, nil
		}
		return f.Edges, true, nil
	}
	f, err := edgemarks.Read(flagVal)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, clicore.Usagef("-edge-marks %s: no such file", flagVal)
		}
		return nil, false, err
	}
	return f.Edges, true, nil
}

// WriteEdgeMarks writes marks as the sidecar of the model at out, returning the sidecar's path.
func WriteEdgeMarks(out string, marks []edgemarks.Edge) (string, error) {
	data, err := edgemarks.Encode(marks)
	if err != nil {
		return "", err
	}
	p := edgemarks.Path(out)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	return p, mediaexr.WriteFile(p, data)
}

// SeamsSuffix is appended to a model's path to name the edges file of the UV seams its .blend source marks, which kiln uv -seams edges:<file> cuts along.
const SeamsSuffix = ".seams.json"

// WorldSuffix is appended to a model's path to name the Radiance HDR image of its .blend source's world, baked to the equirectangular layout an hdr sky reads.
const WorldSuffix = ".world.hdr"

// WriteBlendSidecars writes beside the GLB at out what the conversion of a .blend file found that glTF has no place for: its edge creases, bevel weights and sharp marks as the edge marks sidecar, its UV seams as an edges file for kiln uv -seams edges:<file>, and its world as an HDR image. It returns the paths it wrote, none when the file marks no edge and has no world.
func WriteBlendSidecars(out string, rep sceneimport.Report) ([]string, error) {
	var paths []string
	if len(rep.EdgeMarks) > 0 {
		p, err := WriteEdgeMarks(out, rep.EdgeMarks)
		if err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	if len(rep.Seams) > 0 {
		seams := slices.Clone(rep.Seams)
		slices.SortFunc(seams, func(a, b [2][3]float64) int {
			for i := range 2 {
				for k := range 3 {
					if a[i][k] != b[i][k] {
						if a[i][k] < b[i][k] {
							return -1
						}
						return 1
					}
				}
			}
			return 0
		})
		data, err := json.MarshalIndent(struct {
			Edges [][2][3]float64 `json:"edges"`
		}{seams}, "", "  ")
		if err != nil {
			return nil, err
		}
		p := out + SeamsSuffix
		if err := mediaexr.WriteFile(p, append(data, '\n')); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	if w := rep.World; w != nil {
		p := out + WorldSuffix
		img := &renderpasses.LinearImage{Width: w.Width, Height: w.Height, Pix: w.Pix}
		if err := mediaexr.WriteFileAtomic(p, func(wr io.Writer) error { return renderpasses.EncodeHDR(wr, img) }); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}
