# Development

## Prerequisites

Install on the **Windows host** (not inside WSL — we use Git Bash):

- **Go 1.26.4+** — must be on Windows PATH (`go version` should work in Git Bash)
- **Git for Windows** (provides Git Bash)
- **Node 20+** — needed from M3 onward when the Svelte frontend lands
- **Docker Desktop** — optional; only needed if you want to test the image
  locally. CI builds and publishes the image on every push to `main`.

## Clone and run

```bash
git clone https://github.com/diwacreation3/lyrebird.git
cd lyrebird

cp config.example.yml config.yml
# edit config.yml — set library.music_root and data_dir

go run ./cmd/server --config config.yml