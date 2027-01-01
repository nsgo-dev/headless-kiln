### Fixed

- Open models that decode to more than 128 MiB in every command that reads a model, such as `kiln optimize` and `kiln export`, up to 8 GiB (#3765 by @houko)
