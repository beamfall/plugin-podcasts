## 1. Specify

- [x] 1.1 Commit this change (proposal, spec delta, tasks) with the code.

## 2. Build

- [x] 2.1 `Client.Verify` and `ErrCredentialsRejected` (`podindex.go`, `podindex_terms.go`).
- [x] 2.2 `SetupValidator` (`setup_validator.go`); field names shared with `bundle.go`.
- [x] 2.3 Focused `httptest` tests, failing before the code.

## 3. Verify and land

- [x] 3.1 Focused tests, gofmt, golangci-lint
- [x] 3.2 `openspec validate --all --strict`
- [ ] 3.3 Core registers the validator after a tagged release (owner's yes); then `openspec archive podindex-setup-validation`
