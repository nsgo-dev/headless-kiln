package clitest1

const BakeRoomScene = `version: 4
name: Room
layers:
  - name: main
    objects:
      - id: cam
        "y": 1.2
        posZ: 3
        rotX: -0.2
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 3
        rotX: -0.9
        rotY: 0.4
        light:
          kind: directional
          bake: static
      - id: floor
        scaleX: 4
        scaleZ: 4
        mesh: plane
        lightmap:
          static: true
      - id: block
        "y": 0.5
        mesh: box
        lightmap:
          static: true
`
