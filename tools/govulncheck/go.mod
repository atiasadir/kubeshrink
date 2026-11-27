// SPDX-License-Identifier: Apache-2.0
// govulncheck, pinned in its own module so it builds with the dependencies it was
// released with. Run it with `go tool -modfile=tools/govulncheck/go.mod govulncheck`.
// Update only the tool itself; Dependabot proposes new versions.
module github.com/atiasadir/kubeshrink/tools/govulncheck

go 1.26.11

tool golang.org/x/vuln/cmd/govulncheck

require (
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/telemetry v0.0.0-20261116191925-e77a43154acb // indirect
	golang.org/x/tools v0.53.0 // indirect
	golang.org/x/vuln v1.10.0 // indirect
)
