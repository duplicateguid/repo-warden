package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/tls"
	"udit.ca/arcanum/internal/ui"
)

// TLS setup steps that run mkcert, variables so tests can replace them.
var (
	bootstrapTLSFn = tls.Bootstrap
	ensureMkcertFn = tls.EnsureMkcert
)

// errCANotTrusted is how `arc tls trust` and `regenerate` fail on macOS, where
// nothing trusts the certificate unless the keychain holds the CA.
var errCANotTrusted = errors.New("the CA was not installed into the system keychain; " +
	"fix the problem above, then run `arc tls trust`")

// restartForegroundNotice is needed because a running server does not reload
// its key pair.
const restartForegroundNotice = "Restart `arc daemon foreground` if it is running, so it serves the current certificate"

// The help of `arc tls trust`. Only Linux gets mkcert installed for it.
const (
	tlsTrustShort       = "Install the CA certificate into system and browser trust stores"
	tlsTrustShortDarwin = "Install the CA certificate into the system keychain"

	tlsTrustLong = `Install the CA certificate so every browser (including Firefox and
Chromium-based browsers, which use their own NSS trust stores) trusts the
locally-served HTTPS certificate.

This uses mkcert, installing it (and libnss3-tools) automatically if missing.
It may prompt for your sudo password.`
	tlsTrustLongDarwin = `Install the CA certificate into the system keychain, so browsers trust the
locally-served HTTPS certificate.

This uses mkcert, which you install first with 'brew install mkcert'. Firefox
also needs 'brew install nss'. mkcert may prompt for your password.`
)

func tlsCmd(caps platform.Capabilities) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tls",
		Short: "Manage TLS certificates for HTTPS",
	}

	cmd.AddCommand(tlsStatusCmd())
	cmd.AddCommand(tlsTrustCmd(caps))
	cmd.AddCommand(tlsRegenerateCmd(caps))
	cmd.AddCommand(tlsExportCACmd())

	return cmd
}

func tlsStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show TLS certificate status",
		RunE: func(cmd *cobra.Command, args []string) error {
			certDir := config.TLSDir()
			paths, err := tls.EnsureCerts(certDir)
			if err != nil {
				return fmt.Errorf("checking certs: %w", err)
			}

			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Cert dir:"), certDir)
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("CA cert:"), paths.CACert)
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("Server cert:"), paths.ServerCert)
			fmt.Printf(twoColumnRowFormat, ui.Dim.Render("WSL:"), fmt.Sprintf("%v", tls.IsWSL()))
			return nil
		},
	}
}

func tlsTrustCmd(caps platform.Capabilities) *cobra.Command {
	short, long := tlsTrustShort, tlsTrustLong
	if caps.OS == platform.Darwin {
		short, long = tlsTrustShortDarwin, tlsTrustLongDarwin
	}
	return &cobra.Command{
		Use:   "trust",
		Short: short,
		Long:  long,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := bootstrapTLSFn(config.TLSDir())
			if err != nil {
				return fmt.Errorf("installing trust: %w", err)
			}
			return reportTrust(cmd, caps, res)
		},
	}
}

func tlsRegenerateCmd(caps platform.Capabilities) *cobra.Command {
	return &cobra.Command{
		Use:   "regenerate",
		Short: "Regenerate TLS certificates and reinstall trust",
		RunE: func(cmd *cobra.Command, args []string) error {
			certDir := config.TLSDir()
			if err := checkCanRetrust(caps); err != nil {
				cmd.SilenceUsage = true
				return fmt.Errorf("keeping the current certificates: %w", err)
			}

			// Remove existing certs so they are regenerated from scratch.
			if err := os.RemoveAll(certDir); err != nil {
				return fmt.Errorf("removing old certs: %w", err)
			}

			res, err := bootstrapTLSFn(certDir)
			if err != nil {
				return fmt.Errorf("generating certs: %w", err)
			}

			fmt.Printf(singleLineFormat, ui.Success.Render("Certificates regenerated"))
			return reportTrust(cmd, caps, res)
		},
	}
}

func tlsExportCACmd() *cobra.Command {
	return &cobra.Command{
		Use:   "export-ca",
		Short: "Print the CA certificate path for manual trust installation",
		RunE: func(cmd *cobra.Command, args []string) error {
			certDir := config.TLSDir()
			paths, err := tls.EnsureCerts(certDir)
			if err != nil {
				return fmt.Errorf("ensuring certs: %w", err)
			}

			fmt.Println(paths.CACert)
			return nil
		},
	}
}

// checkCanRetrust fails on macOS when mkcert is missing: deleting the
// certificates then would leave new ones that nothing can trust.
func checkCanRetrust(caps platform.Capabilities) error {
	if caps.OS != platform.Darwin {
		return nil
	}
	_, _, err := ensureMkcertFn()
	return err
}

// reportTrust prints the outcome of installing trust. On macOS it fails when
// the CA did not reach the keychain, and otherwise says to restart the server.
func reportTrust(cmd *cobra.Command, caps platform.Capabilities, res *tls.BootstrapResult) error {
	printBootstrapResult(caps, res)
	if caps.OS != platform.Darwin {
		return nil
	}
	if res == nil || res.Trust == nil || !res.Trust.LinuxTrusted {
		cmd.SilenceUsage = true
		return errCANotTrusted
	}
	fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"), restartForegroundNotice)
	return nil
}

// printBootstrapResult renders the outcome of a TLS bootstrap/trust install.
func printBootstrapResult(caps platform.Capabilities, res *tls.BootstrapResult) {
	if res == nil {
		return
	}
	if res.MkcertInstalled {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), "Installed mkcert")
	}
	if !res.UsedMkcert {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
			mkcertUnavailableMessage(caps, res.MkcertErr))
	}
	if res.Trust == nil {
		return
	}
	if res.Trust.LinuxTrusted {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), caTrustedMessage(caps))
	}
	if res.Trust.WindowsTrusted {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), "Windows trust store updated")
	}
	// On macOS a missing mkcert is already reported above, with the same hint.
	if caps.OS == platform.Darwin && !res.UsedMkcert {
		return
	}
	for _, e := range res.Trust.Errors {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"), e)
	}
}

// mkcertUnavailableMessage says what happens without mkcert. On macOS it gives
// the reason too, which names the command that installs mkcert.
func mkcertUnavailableMessage(caps platform.Capabilities, reason error) string {
	if caps.OS == platform.Darwin && reason != nil {
		return fmt.Sprintf("browsers will not trust the certificate: %v", reason)
	}
	return "mkcert unavailable — Firefox/Chromium may not trust the certificate"
}

// caTrustedMessage names the stores that now hold the CA. On macOS that is
// only certain for the keychain: mkcert skips Firefox, with its own warning,
// when the NSS tools are missing.
func caTrustedMessage(caps platform.Capabilities) string {
	if caps.OS == platform.Darwin {
		return "CA installed into the system keychain"
	}
	return "CA installed into system and browser trust stores"
}
