package help

import (
	"fmt"
	"io"
	"os"
)

const (
	Version     = "0.1.0"
	CommandName = "certman-giga"
)

// Print writes the help text for certman-giga to w.
func Print(w io.Writer) {
	_, _ = fmt.Fprintf(w, `%s %s - cert-manager ACME DNS webhook for Gigahost

USAGE:
  %s [flags]

DESCRIPTION:
  %s is a cert-manager ACME DNS01 solver webhook that creates
  and cleans up TXT records via the Gigahost DNS API. It is deployed as
  a Kubernetes pod alongside cert-manager and configured via an Issuer or
  ClusterIssuer resource.

ENVIRONMENT:
  GROUP_NAME   ACME solver group name (default: acme.gigahost.no)

CONFIGURATION:
  The webhook reads its API token from a Kubernetes Secret referenced by
  the Issuer/ClusterIssuer spec. Set apiTokenSecretRef in the issuer config
  to point to a secret containing the key "api-token".

LINKS:
  Docs:   https://github.com/eskaufel/certman-giga/blob/main/INSTALL.md
  Source: https://github.com/eskaufel/certman-giga
`, CommandName, Version, CommandName, CommandName)
}

// PrintVersion writes the version string to w.
func PrintVersion(w io.Writer) {
	_, _ = fmt.Fprintf(w, "%s version %s\n", CommandName, Version)
}

// PrintAndExit writes help to stdout then exits 0.
func PrintAndExit() {
	Print(os.Stdout)
	os.Exit(0)
}

// PrintVersionAndExit writes the version to stdout then exits 0.
func PrintVersionAndExit() {
	PrintVersion(os.Stdout)
	os.Exit(0)
}
