# gstash

A CLI tool for stashing files in GitHub repositories using client-side AES encryption,
chunking, padding, and distribution across multiple repos for plausible deniability.

**Disclaimer:** This is an experimental/learning project. Do not rely on it for data
safety or security guarantees.

## How It Works

1. **Chunk** — Files are split into fixed-size chunks (configured via `maxSizeKB`).
2. **Encrypt** — Each chunk is AES-256-GCM encrypted with a random key + IV.
3. **Pad** — Each encrypted chunk is padded with random bytes (up to `maxPaddingPercent`)
   so ciphertext sizes are non-deterministic.
4. **Distribute** — Each chunk is uploaded to a randomly selected GitHub repo from your
   configured list via the GitHub Contents API (`PUT /repos/:owner/:repo/contents/:path`).
5. **Metadata** — A `gstash_meta.json` file tracks the virtual filesystem tree, chunk
   locations, encryption keys, and checksums.

On download, the process is reversed: chunks are fetched from GitHub's raw CDN
(`raw.githubusercontent.com`), verified by SHA-256, decrypted, trimmed of padding,
and reassembled.

## Commands

### `upload`

```bash
gstash upload <local-path> [virtual-path]
```

Uploads a file or directory. `virtual-path` controls where it appears in gstash's
virtual filesystem.

```
gstash upload ./secrets.jpg personal/photos/
```

### `view`

```bash
gstash view [virtual-path]
```

Display the virtual filesystem tree with sizes and file/directory counts.

Flags:
- `-d, --depth <n>` — Max tree depth (default: 3)
- `-a, --all` — Show hidden entries
- `-s, --size` — Sort by size (largest first)

```
gstash view personal/
gstash view -d 5 -s
```

### `download`

```bash
gstash download <virtual-path> [local-dest]
```

Reconstruct a file or directory from the virtual filesystem back to local disk.

```
gstash download personal/photos/secrets.jpg ./restored/
```

### `delete`

```bash
gstash delete <virtual-path>
```

**Stub** — simulates progress but does not actually remove chunks or update metadata.

## Configuration

`config.json` in the working directory:

```json
{
  "repos": [
    "https://user:token@github.com/owner/repo1.git",
    "https://user:token@github.com/owner/repo2.git"
  ],
  "encryption": {
    "algorithm": "aes-256-gcm",
    "keyDerivation": "",                        
    "keySize": 32
  },
  "chunking": {
    "maxSizeKB": 20000,
    "maxPaddingPercent": 10,
    "variantsPerChunk": 3
  },
  "stealth": {
    "requestDelayMS": 1000,
    "randomizePaths": true,
    "maxSizePerRepoMB": 2000
  }
}
```

| Field | Description |
|---|---|
| `repos` | GitHub repos with embedded credentials (`https://user:token@github.com/owner/repo.git`) |
| `chunking.maxSizeKB` | Logical chunk size before encryption |
| `chunking.maxPaddingPercent` | Max random padding added after encryption (as % of ciphertext) |
| `chunking.variantsPerChunk` | Number of encrypted variants to upload per chunk — currently only 1 is generated |
| `stealth.maxSizePerRepoMB` | Capacity limit per repo |
| `stealth.requestDelayMS` | Delay between API requests (not yet enforced) |
| `stealth.randomizePaths` | Use random filenames for uploaded chunks (always on) |

## Setup

1. Create one or more private GitHub repositories.
2. Generate a [GitHub personal access token](https://github.com/settings/tokens)
   with `repo` scope.
3. Write a `config.json` with your repos and credentials.
4. Run `gstash upload <path>`.

**Keep `gstash_meta.json` safe** — without it the chunks cannot be located or
decrypted. If the file is lost, your data is unrecoverable.

## Building

### Go

```bash
go build -o gstash ./cmd/main/
```

Requires Go 1.23+.

### Nix

```bash
nix build
# result/bin/gstash
```
