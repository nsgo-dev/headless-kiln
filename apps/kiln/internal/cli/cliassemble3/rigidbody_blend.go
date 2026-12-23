package cliassemble3

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// blendRigidWorld reads the rigid body world of the .blend file at path as kiln rigidbody's bodies file and flags, nil when it has none or Blender mutes it, with the force fields its effector weights let act on it, and what the mapping approximates or leaves out.
func blendRigidWorld(path string) (*blendRigid, error) {
	sc, err := blendsim.ReadFile(path)
	if err != nil {
		return nil, err
	}
	w, err := blendsim.ReadRigidWorld(sc, func(p string) ([]byte, error) { return sc.ReadFile(sc.Value, p) })
	if err != nil && w == nil {
		return nil, err
	}
	if w == nil || !w.Enabled || len(w.Bodies) == 0 {
		return nil, nil
	}
	r := &blendRigid{}
	r.spec, r.settings, r.notes = w.Spec(sc.FPS)
	fields, notes := blendsim.ReadFields(sc)
	r.notes = append(r.notes, notes...)
	fields, gravity := blendsim.Weigh(fields, sc.Value.Get("rigidbody_world").Get("effector_weights"))
	for i := range r.settings.Gravity {
		r.settings.Gravity[i] *= gravity
	}
	for _, f := range fields {
		r.spec.Fields = append(r.spec.Fields, f.Field)
	}
	return r, nil
}

// blendRigid is a .blend file's rigid body world as kiln rigidbody takes it.
type blendRigid struct {
	spec     sceneboids.RigidBodySpec
	settings blendsim.RigidSettings
	notes    []string
}
