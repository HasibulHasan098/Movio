# Contributing to Movio

Thanks for helping! Bug reports, ideas and pull requests are all welcome.

## Reporting a bug

Open an [issue](../../issues/new/choose) and include:

- Movio version (Settings footer) and Windows version
- What you did, what you expected and what happened (a screenshot helps)
- A log if it is about playback or sources: set `MOVIO_LOG=movio.log` before starting Movio and attach the file (remove anything private)

Security problems: see [SECURITY.md](SECURITY.md) instead of opening a public issue.

## Suggesting a feature

Open an issue describing the problem you want solved. Small, focused ideas that fit the app (light, ad-free, native) are the easiest to accept.

## Development setup

You need the [Go toolchain](https://go.dev/dl/) on Windows. See [docs/BUILDING.md](docs/BUILDING.md) for build commands and dev helpers (headless screenshots, source tests) and [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the code layout.

```powershell
go build -ldflags "-H windowsgui" .
go vet ./...
```

## Pull requests

1. Fork, create a branch from `main`, make your change.
2. Keep it focused: one fix or feature per pull request.
3. Run `gofmt` and `go vet`, and check the app starts. For UI changes include a before/after screenshot (`MOVIO_SHOT` renders any screen to a PNG).
4. Describe what changed and why.

## Style

- Go code follows `gofmt`. Keep files small and organised by component (see the layout in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)).
- UI follows the *plainspoken* rules: flat fills, no shadows or gradients, capsule buttons with half-height radius, system sans-serif fonts, icons paired with labels, calm motion.
- Keep CPU and memory low: avoid per-frame allocations and background polling.
- Do not add trackers, analytics or ads.

## Licensing

By contributing you agree that your contribution is released under the [MIT License](LICENSE). Do not submit code you do not have the right to share.

## Conduct

Be kind and constructive. See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
