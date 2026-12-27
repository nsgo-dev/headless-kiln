package climesh

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

// partNamesFS returns fsys serving the .obj or .stl file name with no object named like a socket, and the name it is served under. Neither format has sockets, but NSGo Game takes the node of an OBJ object or group called socket_plate for one, and the node of a file's nameless geometry has the file's name, and would draw neither. ok is false when there is nothing to rename.
func partNamesFS(fsys fs.FS, name string) (out fs.FS, served string, ok bool) {
	if !isOBJOrSTL(name) {
		return nil, "", false
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, "", false
	}
	ext := path.Ext(name)
	served = scenecore8.PartNodeName(strings.TrimSuffix(name, ext)) + ext
	renamed := false
	if strings.EqualFold(ext, ".obj") {
		data, renamed = objPartNames(data)
	}
	if served == name && !renamed {
		return nil, "", false
	}
	return scenelod.ReplaceFS(fsys, map[string][]byte{served: data}), served, true
}

// objPartNames gives the objects and groups of an OBJ file named like sockets the names scenecore8.PartNodeName gives them, numbered where another has that name already; ok is false when there are none.
func objPartNames(data []byte) (out []byte, ok bool) {
	taken := map[string]bool{}
	var sockets []string
	for line := range bytes.Lines(data) {
		if name, is := objGroupName(line); is && !taken[name] {
			taken[name] = true
			if scenecore8.PartNodeName(name) != name {
				sockets = append(sockets, name)
			}
		}
	}
	if len(sockets) == 0 {
		return data, false
	}
	names := make(map[string]string, len(sockets))
	for _, s := range sockets {
		base := scenecore8.PartNodeName(s)
		name := base
		for k := 2; taken[name]; k++ {
			name = fmt.Sprintf("%s_%d", base, k)
		}
		taken[name] = true
		names[s] = name
	}
	out = make([]byte, 0, len(data)+16*len(sockets))
	for line := range bytes.Lines(data) {
		if name, is := objGroupName(line); is && names[name] != "" {
			line = []byte(string(bytes.TrimSpace(line)[:2]) + names[name] + "\n")
		}
		out = append(out, line...)
	}
	return out, true
}

// objGroupName is the name an o or g line of an OBJ file gives the faces after it, as NSGo Game reads it.
func objGroupName(line []byte) (string, bool) {
	line = bytes.TrimSpace(line)
	if !bytes.HasPrefix(line, []byte("o ")) && !bytes.HasPrefix(line, []byte("g ")) {
		return "", false
	}
	return string(line[2:]), true
}
