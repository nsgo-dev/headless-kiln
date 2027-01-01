package clispatial

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// HeldReport is what -equip did with one model; Kept is set when the bone already held it.
type HeldReport struct {
	Model string `json:"model"`
	Bone  string `json:"bone"`
	Kept  bool   `json:"kept,omitempty"`
	// Attach is where the model went, absent when it was kept.
	Attach *authorcrowd.SocketAttachReport `json:"attach,omitempty"`
}

// Summary is what the clip command prints of h.
func (h HeldReport) Summary() string {
	s := filepath.Base(h.Model) + " in " + h.Bone
	if h.Kept {
		s += " as before"
	}
	return s
}

// HoldModels hangs models from the bones of the rig glb, each from its target or, without one, the right hand and then the left. A model the bone already holds, by the name of its file, is left as it is.
func HoldModels(glb []byte, models HeldModels) ([]byte, []HeldReport, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, nil, err
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("-equip: %w", err)
	}
	bones := animcore.InferredBoneMap(doc, rig).Bones
	hands := []string{bones["RightHand"], bones["LeftHand"]}
	var reps []HeldReport
	var attach []authorcrowd.SocketAttachment
	var at []int
	taken := map[string]bool{}
	for _, m := range models {
		bone := m.Target
		if bone == "" {
			for _, h := range hands {
				if h != "" && !taken[h] {
					bone = h
					break
				}
			}
			if bone == "" {
				return nil, nil, errors.New("-equip: the rig has no free hand bone; name the bone, sword.glb:<bone>")
			}
		} else if _, ok := rig.BoneIndex(bone); !ok && bones[bone] != "" {
			bone = bones[bone]
		}
		taken[bone] = true
		stem := strings.TrimSuffix(filepath.Base(m.Path), filepath.Ext(m.Path))
		rep := HeldReport{Model: m.Path, Bone: bone}
		rep.Kept = slices.ContainsFunc(doc.Nodes, func(n gltf.Node) bool {
			return n.Parent >= 0 && doc.Nodes[n.Parent].Name == bone && (n.Name == stem || n.Name == stem+"_mount")
		})
		if !rep.Kept {
			data, err := os.ReadFile(m.Path)
			if err != nil {
				return nil, nil, fmt.Errorf("-equip: %w", err)
			}
			attach, at = append(attach, authorcrowd.SocketAttachment{Name: stem, GLB: data, Target: bone}), append(at, len(reps))
		}
		reps = append(reps, rep)
	}
	if len(attach) == 0 {
		return glb, reps, nil
	}
	out, done, err := authorcrowd.AttachModels(glb, attach)
	if err != nil {
		return nil, nil, fmt.Errorf("-equip: %w", err)
	}
	for i, k := range at {
		reps[k].Attach = &done[i]
	}
	return out, reps, nil
}
