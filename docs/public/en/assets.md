---
title: Free 3D assets
description: Search open model, material and HDRI libraries, download assets with their licence and credit, and use them in scenes.
group: Guides
order: 30
---

`kiln assets` searches open model, material and HDRI libraries and downloads an asset into a directory of its own, with its licence, credit and the SHA-256 of every file, in the forms kiln's other commands read: models as `.glb`, materials as `*.material.yaml` and HDRIs ready for an `hdr` sky.

## Search, get, import, render

```sh
kiln assets search armchair -type model
kiln assets get polyhaven:ArmChair_01
kiln import assets/polyhaven-ArmChair_01/ArmChair_01.glb -o chair.scene.yaml
kiln render chair.scene.yaml -o out/chair.png
```

`search` lists each result's `<source>:<id>`, type, licence, author, polycount, page and preview link; `-source` picks one library, `-limit` the number of results, and `-json` gives agents the same facts. `kiln assets thumb <source>:<id> -o preview.png` saves the preview as a PNG.

`get` writes into `assets/<source>-<id>/` unless `-o` names another directory. Files download into a temporary directory beside it and move into place only once every size and checksum the library states matches and the whole asset is within `-max-mb`; archive entries that would land outside the directory are refused. Models from glTF, OBJ or STL are converted to `<id>.glb` through kiln's own loader (`-format gltf` keeps the library's files instead), and every `.glb` is test-loaded, so a model kiln cannot read is flagged at download rather than at import.

The asset's `kiln-asset.yaml` records where it came from: source, id, page, SPDX licence, author, the attribution line to credit, the download URLs, the size and SHA-256 of each file and when it was retrieved. Running `get` again checks the files against it and downloads again only what changed or went missing.

Edit the imported scene like any other. A material download is a `*.material.yaml` whose maps sit beside it; preview it with `kiln material assets/polyhaven-rock_wall_08/rock_wall_08.material.yaml` and name it in a scene object's `material`, by its path from the scene's directory. For an HDRI, `get` prints the sky to put in the scene:

```yaml
environment:
  sky:
    kind: hdr
    hdr: assets/polyhaven-abandoned_bakery/abandoned_bakery_1k.hdr
```

The `hdr` sky reads Radiance `.hdr` and scanline OpenEXR `.exr`, so ambientCG's EXR panoramas work too; `get` test-decodes an EXR and warns instead of printing a sky when it is tiled, deep, multi-part or PXR24, B44 or DWA compressed.

## Libraries

| Source | Assets | Licences | Key |
| --- | --- | --- | --- |
| `polyhaven` | models, materials, HDRIs | CC0 | none |
| `ambientcg` | materials, models, HDRIs (EXR) | CC0 | none |
| `sketchfab` | models | per model | `SKETCHFAB_API_TOKEN` to download |
| `polypizza` | low-poly models | CC0, CC-BY | `POLYPIZZA_API_KEY` |
| `smithsonian` | 3D scans | CC0 | `DATA_GOV_API_KEY` |
| `nasa` | spacecraft, terrain, printable STL | public domain | none |
| `objaverse` | models | per model | none |
| `fuel` | robotics models | per model | none |

`kiln assets sources` shows which are usable now, their terms pages and where to get each key. `-source all`, the default, searches every library that needs no key and those whose key is set, in parallel with a timeout each, and ranks name matches first.

- Poly Haven's API terms ask clients to name themselves and to credit Poly Haven; kiln sends a User-Agent naming kiln, and the attribution line credits it.
- Sketchfab search works without a token; downloads need one. Only models Sketchfab marks downloadable are listed.
- NASA's models are public domain, but NASA's insignia and logos on them are restricted by its media usage guidelines. Its file list comes from GitHub's API, which allows 60 unauthenticated requests an hour; a token in `GITHUB_TOKEN` or `GH_TOKEN` raises that.
- Objaverse is a dataset (ODC-By) of Sketchfab models, each under its own licence. Its metadata comes in 160 shards; a search indexes a few more each run into the cache and says how much it covered.
- Gazebo Fuel models are Z-up, so they import lying on their side until rotated.

## Licences

By default search and `get` keep CC0, public domain, CC-BY and CC-BY-SA. `-license cc0,cc-by` narrows that to the families named. NonCommercial and NoDerivatives licences appear in search only with `-include-nc-nd` or when `-license` names them, and `get` downloads them only with `-include-nc-nd`, with a warning. CC-BY and CC-BY-SA require credit: use the `attribution` line from `kiln-asset.yaml`.

`get` also writes the credit into NSGo Game's import sidecar beside every file of the asset, `kiln-asset.yaml` included: the author (the library when the asset names none), SPDX licence, page as `source` and the attribution line as `notice`. `go tool game release` and `go tool game credits` read it, however the game lists the files. A credit already in a sidecar is kept, and a licence that is not an SPDX expression is a warning instead. `-json` lists the sidecars under `credits`.

## API keys

```sh
kiln assets key set polypizza
kiln assets key list
kiln assets key remove polypizza
kiln assets setup
```

`key set` prints where to get the key and, at a terminal, offers to open that page (`-open` opens it without asking, `-no-open` never asks); it then reads the key without echoing it, or one line of stdin when stdin is not a terminal. It never takes the key as an argument. The key is checked with the library before it is saved, to the system keychain, or, where there is none, to `credentials.yaml` in kiln's user config directory as plain text readable only by you. `key list` shows at most a key's last four characters and where it came from. `setup` walks through every library that takes a key.

An environment variable wins over the keychain, and the keychain over the file. When a search or `get` at a terminal needs a key that is not set, kiln offers to set it up on the spot; declining is remembered in `assets-state.yaml` and not asked again. `-json` runs and CI never prompt: they report the missing key in `needsKey`, with its page and the command a person runs.

## Cache

Search and metadata responses are cached for 24 hours under `<user cache dir>/kiln/assets`, and downloaded files are reused while their checksums hold; `-refresh` asks the libraries again. Requests time out, run at most four at a time and retry 429 and 5xx answers with backoff.

## Libraries kiln does not search

- Kenney, Quaternius, ShareTextures and 3DTextures.me publish free assets without a machine-readable index; download them from their sites. Many Quaternius models are also on Poly Pizza.
- Thingiverse's API and terms sit behind a browser challenge, so automated use could not be confirmed as allowed. BlenderKit's free assets use its own royalty-free licence rather than Creative Commons, and need an account.
- TurboSquid, CGTrader, Free3D and Fab offer no public download API, mix free and paid licences that do not allow redistribution in the same way, and forbid scraping.
