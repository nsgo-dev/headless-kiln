### Added

- Add `kiln gen image`, `turnaround` and `model` for OpenAI-compatible image generation and edits and Tencent Hunyuan 3D, cached per request with provenance sidecars (#200 by @houko).
- Add `kiln gen keys` to store provider keys and base URLs beside the `kiln assets` keys (#200 by @houko).
- Add the `*.character.yaml` format and `kiln character`, which runs a character from turnaround to model, optional rig, scene and turntable, redoing only the steps whose inputs changed (#200 by @houko).
