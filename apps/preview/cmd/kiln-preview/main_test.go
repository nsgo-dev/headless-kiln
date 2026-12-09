package main

import (
	"bytes"
	"errors"
	"flag"
	"testing"
)

func TestParseArgs(t *testing.T) {
	t.Run("positional only", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"model.glb"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if opts.assetPath != "model.glb" || opts.animPath != "" {
			t.Fatalf("got %+v, want assetPath=model.glb animPath=''", opts)
		}
	})

	t.Run("flag before path", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"-anim", "clip.cutscene.yaml", "scene.scene.yaml"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if opts.assetPath != "scene.scene.yaml" || opts.animPath != "clip.cutscene.yaml" {
			t.Fatalf("got %+v", opts)
		}
	})

	t.Run("flag after path", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"scene.scene.yaml", "-anim", "clip.cutscene.yaml"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if opts.assetPath != "scene.scene.yaml" || opts.animPath != "clip.cutscene.yaml" {
			t.Fatalf("got %+v", opts)
		}
	})

	t.Run("new window and separator", func(t *testing.T) {
		var buf bytes.Buffer
		opts, err := parseArgs([]string{"-anim", "clip.cutscene.yaml", "-new-window", "--", "scene.scene.yaml"}, &buf)
		if err != nil {
			t.Fatalf("parseArgs error = %v", err)
		}
		if !opts.newWindow || opts.assetPath != "scene.scene.yaml" || opts.animPath != "clip.cutscene.yaml" {
			t.Fatalf("got %+v", opts)
		}
	})

	t.Run("missing path", func(t *testing.T) {
		var buf bytes.Buffer
		if _, err := parseArgs(nil, &buf); err == nil {
			t.Fatal("expected error for missing path")
		}
	})

	t.Run("help flag", func(t *testing.T) {
		var buf bytes.Buffer
		_, err := parseArgs([]string{"-h"}, &buf)
		if !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("got err=%v, want flag.ErrHelp", err)
		}
	})
}
