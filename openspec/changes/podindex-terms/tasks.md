## 1. Specify

- [x] 1.1 Commit this change (proposal, spec delta, tasks) before the code.

## 2. Build

- [x] 2.1 Operator-only credentials; blank credentials disable the leg (`podindex.go`).
- [x] 2.2 Product User-Agent from the bundle version (`podindex.go`, `bundle.go`).
- [x] 2.3 `ResponseDoer`, header-bounded in-memory cache, request budget and backoff (`podindex_terms.go`).
- [x] 2.4 Focused `httptest` tests, each failing with its fix reverted.

## 3. Verify and land

- [x] 3.1 Focused tests, gofmt, golangci-lint
- [x] 3.2 `openspec validate --all --strict`
- [ ] 3.3 After landing: `openspec archive podindex-terms`
