## 1. Specify

- [x] 1.1 Commit this change (proposal, spec delta, tasks) before the code.

## 2. Build

- [x] 2.1 Add the tag mapping (`hydrate.go`): `Hydration`, `MapHydration`, path fallbacks.
- [x] 2.2 Add the filename parser (`parse.go`): `Parser`, `NewParser`.
- [x] 2.3 Declare the landing Media fields in `bundle.go` (show grouping reuses the `episode` holder relation).
- [x] 2.4 Add parser conformance vectors, unit tests and `FuzzParseFilename`.
- [x] 2.5 Update `README.md` and `AGENTS.md`.

## 3. Verify and land

- [x] 3.1 `go test ./...`
- [x] 3.2 `openspec validate --all --strict`
- [x] 3.3 Scoped checks (non-core repos land on scoped checks)
- [ ] 3.4 After landing: `openspec archive local-episode-metadata`
