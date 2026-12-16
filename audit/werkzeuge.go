//go:build werkzeuge

// Package werkzeuge pins the check tools of the suite (staticcheck, govulncheck) in a module of their own, so their
// dependencies stay out of the module graph of the program.
//
// The blank imports make the tools DIRECT dependencies. Dependabot only raises those; it does not recognise the `tool`
// directive alone (as of 2026-10, dependabot-core PR #13655 open). They run through `go tool` (directives in go.mod)
// or are built by scripts/_go_check.sh.
package werkzeuge

import (
	_ "golang.org/x/vuln/cmd/govulncheck"
	_ "honnef.co/go/tools/cmd/staticcheck"
)
