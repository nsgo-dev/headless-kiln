// Package modelfile reads model files for kiln's commands.
//
// NSGo Game stops at 128 MiB of decoded geometry, a limit for games that load what others send them. Kiln opens the files its user names, its own liquids, scans and dense sculpts among them, which decode to more.
package modelfile

import (
	"io/fs"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// MaxDecodedBytes is the most geometry kiln decodes of one model. It still stops a damaged or hostile file that claims more.
const MaxDecodedBytes = 8 << 30

var options = gltf.LoadOptions{MaxDecodedBytes: MaxDecodedBytes}

// Load is [gltf.Load] with kiln's limit.
func Load(data []byte, resolver gltf.BufferResolver) (*gltf.Document, error) {
	return gltf.LoadWithOptions(data, resolver, options)
}

// LoadFS is [gltf.LoadFS] with kiln's limit.
func LoadFS(fsys fs.FS, path string) (*gltf.Document, error) {
	return gltf.LoadFSWithOptions(fsys, path, options)
}

// LoadModelFS is [gltf.LoadModelFS] with kiln's limit.
func LoadModelFS(fsys fs.FS, path string) (*gltf.Document, error) {
	return gltf.LoadModelFSWithOptions(fsys, path, options)
}
