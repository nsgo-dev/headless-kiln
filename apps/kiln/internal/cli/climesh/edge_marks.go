package climesh

import (
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// EdgeMarksNone is the -edge-marks value that ignores the input's sidecar.
const EdgeMarksNone = "none"

// DefineEdgeMarks adds the -edge-marks flag that `kiln subdiv`, `kiln bevel`, `kiln edgesplit` and `kiln edgemark` read edge marks from.
func DefineEdgeMarks(fs *flag.FlagSet) *string {
	return fs.String("edge-marks", "", "edge marks sidecar `file` to read (default <input>"+edgemarks.Suffix+" when it exists; none reads none); the marks carried onto the output go to <output>"+edgemarks.Suffix)
}

// LoadEdgeMarks reads the edge marks the -edge-marks value flagVal names for the model at inPath: the sidecar beside it when flagVal is empty, none for EdgeMarksNone, or the named file, which must exist. ok reports whether a sidecar was read, so the command writes one beside its output.
func LoadEdgeMarks(flagVal, inPath string) (marks []edgemarks.Edge, ok bool, err error) {
	switch flagVal {
	case EdgeMarksNone:
		return nil, false, nil
	case "":
		f, err := edgemarks.ReadIfExists(edgemarks.Path(inPath))
		if err != nil || f == nil {
			return nil, false, err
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
