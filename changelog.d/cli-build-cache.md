### Added

- Reuse the `.glb` built from a `*.cad.yaml`, `*.sculpt.yaml` or `*.assembly.yaml` across `render`, `views`, `turntable`, `inspect` and `check -budget` runs from a content-addressed cache in `<user cache dir>/kiln/builds`, with `-no-cache` to build afresh (#187 by @houko).
