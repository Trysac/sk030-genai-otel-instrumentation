# Stack

## Used

| Tool | Why |
|---|---|
| Go >= 1.23 | Oldest supported release line; one toolchain covers build, test and format. |
| Go modules | Built-in dependency management with checksum verification. |
| gofmt + go vet | The canonical formatter and static checks. |
| go test | Built-in tests, race detection and coverage. |
| govulncheck | Reports only vulnerabilities reachable from the code. |
| gitleaks | Secret scanning locally. |

## Discarded

| Tool | Why not |
|---|---|
| golangci-lint | Large external tool; `go vet` is sufficient. |
| testify | Standard `testing` package keeps the module dependency-free. |