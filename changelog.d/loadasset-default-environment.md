### Fixed

- Render `*.cad.yaml`, `*.sculpt.yaml` and `*.assembly.yaml` assets lit through `kiln.LoadAsset` by building their default environment through NSGo Game's scene builder instead of leaving `ToneMap.Exposure` at zero (#168 by @oneo-me).
