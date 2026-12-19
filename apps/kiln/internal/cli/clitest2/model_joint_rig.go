package clitest2

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// heroScene places rig.glb as the object hero at x = 1, with a goal for its arm.
const HeroScene = `version: 4
name: Hero
layers:
  - name: stage
    objects:
      - id: view
        "y": 1
        posZ: 4
        camera:
          fov: 45
          current: true
      - id: key
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: hero
        x: 1
        model: rig.glb
      - id: goal
        x: 1.6
        "y": 0.7
`

// heroCutscene bends hero's skeleton toward goal with an ik track on its glTF joints, easing in over the first half second, and wiggles the tip joint with an animation clip.
const HeroCutscene = `version: 2
kind: timeline
scene: hero.scene.yaml
length: 1s
tracks:
  - id: arm
    kind: ik
    upper: hero/j_root
    lower: hero/j_mid
    end: hero/j_tip
    clips:
      - {start: 0s, duration: 1s, easeIn: 500ms, target: goal, pole: [1, 0.6, 1]}
  - id: wiggle
    kind: animation
    target: hero/j_tip
    clips:
      - {start: 0s, duration: 1s, animation: wiggle.animation.yaml}
`

func CodesOf(ds []diag.Diagnostic) map[string]int {
	out := map[string]int{}
	for _, d := range ds {
		out[d.Code]++
	}
	return out
}
