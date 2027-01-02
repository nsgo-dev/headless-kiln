### Changed

- A path-traced picture that the GPU cannot draw says so on stderr before the CPU starts, with the node that needs it, what to change to stay on the GPU, how long it will take and how far it is (#3881 by @houko)

### Fixed

- A file that fails to build inside `kiln review`, `render` or `batch` gives its fault alone, with file and line, instead of a JSON error and the command's usage (#3881 by @houko)
- A `coats` entry whose `from` names a part of another file says which names the model has and what to do instead (#3881 by @houko)
