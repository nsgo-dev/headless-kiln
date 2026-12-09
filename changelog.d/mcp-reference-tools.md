### Added

- Serve `views`, `compare`, `fit` and `export` as `kiln mcp` tools, with the views sheet and compare overlay returned as images on `image` (#109 by @houko).
- Return the `build` tool's `preview` PNG as an image (#109 by @houko).

### Changed

- Follow a usage error with the usage line, the named flag's description and a pointer to `kiln help <command>` instead of every flag, and with `-json` with nothing beyond the error line (#109 by @houko).
- Leave stderr out of `kiln mcp` results whose JSON document already holds the failure (#109 by @houko).
