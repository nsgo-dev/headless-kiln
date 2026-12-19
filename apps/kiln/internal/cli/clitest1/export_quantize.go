package clitest1

const QuantizeScene = `version: 4
name: Quant
layers:
  - name: main
    objects:
      - id: crate
        x: 3
        rotY: 0.6
        scaleX: 2
        mesh: box
      - id: ball
        x: -2
        "y": 1
        mesh: sphere
      - id: chest
        posZ: 2
        mesh: box
        children:
          - id: lid
            "y": 1.05
            mesh: box
      - id: spinner
        posZ: -2
        mesh: cylinder
`

const QuantizeAnimation = "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotY\n    keys: [{time: 0, value: 0}, {time: 1, value: 3}]\n"

const QuantizeCutscene = `version: 2
kind: timeline
scene: q.scene.yaml
length: 1s
tracks:
  - id: spin
    kind: animation
    target: spinner
    clips:
      - {start: 0s, duration: 1s, animation: spin.animation.yaml}
`
