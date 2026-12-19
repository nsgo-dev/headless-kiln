package clitest1

const AnimContactsScene = `version: 4
name: Drop
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 6
        camera: {fov: 60, current: true}
      - id: sun
        rotX: -0.7
        light: {kind: directional}
      - id: ground
        "y": -0.05
        csg: {shape: box, size: [4, 0.1, 4]}
      - id: box
        "y": 2
        csg: {shape: box, size: [0.3, 0.3, 0.3]}
      - id: twinA
        "x": 1.5
        "y": 1
        csg: {shape: box, size: [0.3, 0.3, 0.3]}
      - id: twinB
        "x": 1.6
        "y": 1
        csg: {shape: box, size: [0.3, 0.3, 0.3]}
      - id: crate
        "x": -1.5
        "y": 0.15
        csg: {shape: box, size: [0.3, 0.3, 0.3]}
      - id: chest
        posZ: 1.5
        "y": 0.5
        mesh: box
        scaleX: 0.4
        scaleY: 0.4
        scaleZ: 0.4
        children:
          - id: lid
            "y": 1.05
            mesh: box
`
