package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/tls"
	"udit.ca/arcanum/internal/ui"
)

func tlsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tls",
		Short: "Manage TLS certificates for HTTPS",
	}

	cmd.AddCommand(tlsStatusCmd())
	cmd.AddCommand(tlsTrustCmd())
	cmd.AddCommand(tlsRegenerateCmd())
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

func tlsTrustCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "trust",
		Short: "Install the CA certificate into system and browser trust stores",
		Long: `Install the CA certificate so every browser (including Firefox and
Chromium-based browsers, which use their own NSS trust stores) trusts the
locally-served HTTPS certificate.

This uses mkcert, installing it (and libnss3-tools) automatically if missing.
It may prompt for your sudo password.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := tls.Bootstrap(config.TLSDir())
			if err != nil {
				return fmt.Errorf("installing trust: %w", err)
			}
			printBootstrapResult(res)
			return nil
		},
	}
}

func tlsRegenerateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "regenerate",
		Short: "Regenerate TLS certificates and reinstall trust",
		RunE: func(cmd *cobra.Command, args []string) error {
			certDir := config.TLSDir()

			// Remove existing certs so they are regenerated from scratch.
			if err := os.RemoveAll(certDir); err != nil {
				return fmt.Errorf("removing old certs: %w", err)
			}

			res, err := tls.Bootstrap(certDir)
			if err != nil {
				return fmt.Errorf("generating certs: %w", err)
			}

			fmt.Printf(singleLineFormat, ui.Success.Render("Certificates regenerated"))
			printBootstrapResult(res)
			return nil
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

// printBootstrapResult renders the outcome of a TLS bootstrap/trust install.
func printBootstrapResult(res *tls.BootstrapResult) {
	if res == nil {
		return
	}
	if res.MkcertInstalled {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), "Installed mkcert")
	}
	if !res.UsedMkcert {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"),
			"mkcert unavailable — Firefox/Chromium may not trust the certificate")
	}
	if res.Trust == nil {
		return
	}
	if res.Trust.LinuxTrusted {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), "CA installed into system and browser trust stores")
	}
	if res.Trust.WindowsTrusted {
		fmt.Printf(twoColumnRowFormat, ui.Success.Render("✓"), "Windows trust store updated")
	}
	for _, e := range res.Trust.Errors {
		fmt.Printf(twoColumnRowFormat, ui.Warning.Render("⚠"), e)
	}
}
