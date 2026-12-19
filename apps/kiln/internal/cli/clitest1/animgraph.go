package clitest1

// heroGraph is an animation graph over the skinned template's rig: a speed blend space from idle through walk to run, and a rest state a bool switches to.
const HeroGraph = `type: animgraph
version: 1
model: rig.glb
params:
  - {name: speed, type: float}
  - {name: rest, type: bool}
root:
  layers:
    - name: base
      machine:
        entry: locomotion
        states:
          - name: locomotion
            blend1d:
              param: speed
              samples:
                - {at: 0, clip: idle}
                - {at: 1.4, clip: walk}
                - {at: 3, clip: run}
          - name: resting
            clip: idle
        transitions:
          - {from: locomotion, to: resting, when: rest, xfade: 0.2}
`
