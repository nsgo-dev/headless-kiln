// Package media writes what kiln renders to disk: PNG frames, an animated GIF with one deterministic palette, a contact sheet labelled with frame numbers, the frames manifest, and an MP4 through an external ffmpeg. It depends on the standard library only and never on the renderer, so every output is a pure function of the pixels it is given.
package mediaexr

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

// FrameName is the file name of frame n (1-based) in a frames directory, frame-%06d.png like NSGo Game's movie capture (gamedebug movie.go:619).
func FrameName(n int) string { return fmt.Sprintf("frame-%06d.png", n) }

// frameNamePattern is FrameName as an ffmpeg image2 pattern.
const frameNamePattern = "frame-%06d.png"

// EncodePNG writes img to w as a PNG with the default compression level, the encoder setting NSGo Game uses for movie frames (gamedebug movie.go:747).
func EncodePNG(w io.Writer, img image.Image) error {
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	return enc.Encode(w, img)
}

// WritePNG writes img to path as a PNG. The file appears complete or not at all: it is written to a temporary file in the same directory and renamed over path.
func WritePNG(path string, img image.Image) error {
	return WriteFileAtomic(path, func(w io.Writer) error { return EncodePNG(w, img) })
}

// writeFileAtomic writes path through write into a temporary sibling file and renames it into place, so a reader or a crashed run never leaves a truncated output under the final name. The temporary file is removed on any failure. A missing folder of path is created.
func WriteFileAtomic(path string, write func(w io.Writer) error) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: write %s: %w", path, err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return fmt.Errorf("media: write %s: %w", path, err)
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if err = write(f); err != nil {
		return fmt.Errorf("media: write %s: %w", path, err)
	}
	if err = f.Close(); err != nil {
		return fmt.Errorf("media: write %s: %w", path, err)
	}
	// CreateTemp makes the file 0600; outputs are ordinary files that other tools and users read.
	if err = os.Chmod(tmp, 0o644); err != nil {
		return fmt.Errorf("media: write %s: %w", path, err)
	}
	if err = os.Rename(tmp, path); err != nil {
		return fmt.Errorf("media: write %s: %w", path, err)
	}
	return nil
}
