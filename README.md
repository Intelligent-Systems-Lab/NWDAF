# NWDAF

Network Data Analytics Function based on 3GPP TS 29.520.

This research implementation includes both Release 18-aligned NWDAF service
behavior and project-defined extensions for distributed and hierarchical
federated learning. The hierarchical topology fields and orchestration behavior
are experimental additions; they are not defined by 3GPP TS 29.520. The Go
process owns the external SBI and delegates model-training logic to its private
PyMTLF backend.

Requires Go 1.26.2. Linting requires golangci-lint v2.11.4 and deadcode:

```bash
go install golang.org/x/tools/cmd/deadcode@v0.50.0
```

## Build

```bash
make build
```

## Run

```bash
make run CONFIG=/path/to/nwdafcfg.yaml
```

## Test

```bash
make test
```

## Lint

```bash
make lint
```

`make lint` runs golangci-lint (`.golangci.yml`), the file-size check
(`scripts/structure_check.go`, limits and exceptions in `structure-check.json`),
and `deadcode ./cmd/...` against `deadcode-allowlist.txt`. Exceptions to these
checks are listed in those three files; each states why it exists and which
refactor step removes it.

## License

Apache-2.0
