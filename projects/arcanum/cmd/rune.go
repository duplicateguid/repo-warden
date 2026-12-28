package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/plugin"
)

// discoverRunesFn is the function used for rune discovery. Replaceable in tests.
var discoverRunesFn = func() ([]*plugin.DiscoveredPlugin, error) {
	return plugin.Discover(config.RunesDir())
}

func newRuneCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rune",
		Short: "Manage arcanum rune plugins",
		Long: `Install, update, list, and remove arcanum rune plugins.

Runes extend arc with additional commands. Each rune is a standalone
executable installed in the arcanum runes directory with a rune.yaml manifest.`,
	}

	cmd.AddCommand(newRuneInstallCmd())
	cmd.AddCommand(newRuneRemoveCmd())
	cmd.AddCommand(newRuneListCmd())
	cmd.AddCommand(newRuneInfoCmd())
	cmd.AddCommand(newRuneUpdateCmd())
	cmd.AddCommand(newRuneEnableCmd())
	cmd.AddCommand(newRuneDisableCmd())

	return cmd
}

// --- install ---

func newRuneInstallCmd() *cobra.Command {
	var (
		force      bool
		fromSource string
		branch     string
	)
	cmd := &cobra.Command{
		Use:   "install <source>",
		Short: "Install a rune plugin",
		Long: `Install a rune from a local path, GitHub release, or git repository.

Supported source formats:
  ./path/to/plugin              Local directory (copies plugin files)
  org/repo                      GitHub release asset (recommended)
  org/repo@v1.2.0               Specific release version
  https://host/repo.git         Full HTTPS URL
  git@host:org/repo.git         SSH URL

From-source mode (builds from a monorepo's projects/ directory):
  arc rune install <name> --from-source <org/repo> [--branch <branch>]

Examples:
  arc rune install ./projects/my-rune
  arc rune install <owner>/<repo>
  arc rune install <owner>/<repo>@v1.2.0
  arc rune install golem --from-source <owner>/<repo>`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := plugin.InstallOpts{
				Force:      force,
				FromSource: fromSource,
				Branch:     branch,
			}
			manifest, err := plugin.Install(cmd.Context(), args[0], config.RunesDir(), opts)
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "✓ Rune %q (v%s) installed successfully\n", manifest.Name, manifest.Version)
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite existing rune")
	cmd.Flags().StringVar(&fromSource, "from-source", "", "Clone git repository and install rune from projects/ subdirectory")
	cmd.Flags().StringVar(&branch, "branch", "main", "Git branch or tag to clone when using --from-source")
	return cmd
}

// --- remove ---

func newRuneRemoveCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:               "remove <name>",
		Short:             "Remove an installed rune",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeRuneNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !yes {
				confirmed, err := confirmRemoval(cmd, "rune", name)
				if err != nil || !confirmed {
					return err
				}
			}

			if err := plugin.Remove(name, config.RunesDir()); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "✓ Rune %q removed\n", name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")
	return cmd
}

// --- list ---

func newRuneListCmd() *cobra.Command {
	var jsonOutput bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List installed runes",
		RunE: func(cmd *cobra.Command, args []string) error {
			plugins, err := discoverRunesFn()
			if err != nil {
				return fmt.Errorf("discovering runes: %w", err)
			}

			w := cmd.OutOrStdout()

			if len(plugins) == 0 {
				if jsonOutput {
					_, _ = fmt.Fprintln(w, "[]")
					return nil
				}
				_, _ = fmt.Fprintln(w, "No runes installed.")
				return nil
			}

			if jsonOutput {
				return printRunesJSON(w, plugins)
			}
			return printRunesTable(w, plugins)
		},
	}
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output in JSON format")
	return cmd
}

type runeEntry struct {
	Name             string `json:"name"`
	Version          string `json:"version"`
	ShortDescription string `json:"shortDescription"`
	Enabled          bool   `json:"enabled"`
	Path             string `json:"path"`
	Source           string `json:"source"`
	SourceType       string `json:"sourceType"`
	Parent           string `json:"parent,omitempty"`
	Command          string `json:"command"`
}

func printRunesJSON(w io.Writer, plugins []*plugin.DiscoveredPlugin) error {
	entries := make([]runeEntry, 0, len(plugins))
	for _, p := range plugins {
		entries = append(entries, runeEntry{
			Name:             p.Manifest.Name,
			Version:          p.Manifest.Version,
			ShortDescription: p.Manifest.ShortDescription,
			Enabled:          p.Manifest.IsEnabled(),
			Path:             p.Dir,
			Source:           runeSource(p.Manifest),
			SourceType:       runeSourceType(p.Manifest),
			Parent:           p.Manifest.Parent,
			Command:          runeCommand(p.Manifest),
		})
	}

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling JSON: %w", err)
	}
	_, _ = fmt.Fprintln(w, string(data))
	return nil
}

func printRunesTable(w io.Writer, plugins []*plugin.DiscoveredPlugin) error {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tCOMMAND\tVERSION\tSTATUS\tDESCRIPTION\tSOURCE")

	for _, p := range plugins {
		status := "enabled"
		if !p.Manifest.IsEnabled() {
			status = "disabled"
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			p.Manifest.Name,
			runeCommand(p.Manifest),
			p.Manifest.Version,
			status,
			p.Manifest.ShortDescription,
			runeSource(p.Manifest),
		)
	}

	return tw.Flush()
}

func runeCommand(m *plugin.PluginManifest) string {
	if m.Parent != "" {
		return m.Parent + " " + m.Name
	}
	return m.Name
}

func runeSource(m *plugin.PluginManifest) string {
	if m.Source != nil && m.Source.URL != "" {
		return m.Source.URL
	}
	return "(local)"
}

func runeSourceType(m *plugin.PluginManifest) string {
	if m.Source != nil && m.Source.Type != "" {
		return m.Source.Type
	}
	return "local"
}

// --- info ---

func newRuneInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "info <name>",
		Short:             "Show details about an installed rune",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeRuneNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			return showRuneInfo(cmd, args[0])
		},
	}
}

func showRuneInfo(cmd *cobra.Command, name string) error {
	manifest, dir, err := plugin.LoadRune(config.RunesDir(), name)
	if err != nil {
		return fmt.Errorf("reading rune %q: %w", name, err)
	}

	printRuneInfo(cmd.OutOrStdout(), manifest, dir)
	return nil
}

func printRuneInfo(w io.Writer, manifest *plugin.PluginManifest, dir string) {
	printRuneFields(w, manifest, dir)
	printRuneSubcommands(w, manifest.Subcommands)
	printRuneExamples(w, manifest.Examples)
}

func printRuneFields(w io.Writer, manifest *plugin.PluginManifest, dir string) {
	printField(w, "Name", manifest.Name)
	printField(w, "Version", manifest.Version)
	printField(w, "Description", manifest.ShortDescription)
	printField(w, "Status", runeEnabledStatus(manifest))
	printField(w, "Author", manifest.Author)
	printField(w, "Homepage", manifest.Homepage)
	printField(w, "Installed at", dir)
	printField(w, "Executable", manifest.Command)
	if manifest.Parent != "" {
		printField(w, "Parent", manifest.Parent)
		printField(w, "Usage", fmt.Sprintf("arc %s %s", manifest.Parent, manifest.Name))
	}
	printField(w, "Source", formatSource(manifest.Source))
	printField(w, "Platforms", formatPlatforms(manifest.Platforms))
}

func runeEnabledStatus(manifest *plugin.PluginManifest) string {
	if manifest.IsEnabled() {
		return "enabled"
	}
	return "disabled"
}

func printRuneSubcommands(w io.Writer, subcommands []plugin.Subcommand) {
	if len(subcommands) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "%-18s\n", "Subcommands:")
	for _, sub := range subcommands {
		_, _ = fmt.Fprintf(w, "  %s%-16s %s\n", runeSubcommandMarker(sub), sub.Name, sub.Description)
	}
}

func runeSubcommandMarker(sub plugin.Subcommand) string {
	if sub.Default {
		return "* "
	}
	return "  "
}

func printRuneExamples(w io.Writer, examples []string) {
	if len(examples) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "%-18s\n", "Examples:")
	for _, ex := range examples {
		_, _ = fmt.Fprintf(w, singleLineFormat, ex)
	}
}

func printField(w io.Writer, label, value string) {
	if value == "" {
		return
	}
	_, _ = fmt.Fprintf(w, "%-18s %s\n", label+":", value)
}

func formatSource(s *plugin.SourceInfo) string {
	if s == nil {
		return ""
	}
	parts := []string{s.Type}
	if s.URL != "" {
		parts = append(parts, s.URL)
	}
	if s.Ref != "" {
		parts = append(parts, "@"+s.Ref)
	}
	return strings.Join(parts, " ")
}

func formatPlatforms(platforms []plugin.Platform) string {
	if len(platforms) == 0 {
		return ""
	}
	entries := make([]string, 0, len(platforms))
	for _, p := range platforms {
		entries = append(entries, p.OS+"/"+p.Arch)
	}
	return strings.Join(entries, ", ")
}

// --- update ---

func newRuneUpdateCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "update [name]",
		Short:             "Update installed runes",
		Long:              "Update one or all installed runes to their latest version.",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeRuneNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return runUpdateSingle(cmd, args[0])
			}
			return runUpdateAll(cmd)
		},
	}
}

func runUpdateSingle(cmd *cobra.Command, name string) error {
	result, err := plugin.Update(cmd.Context(), name, config.RunesDir())
	if err != nil {
		return err
	}
	printUpdateResult(cmd.OutOrStdout(), result)
	return nil
}

func runUpdateAll(cmd *cobra.Command) error {
	plugins, err := plugin.Discover(config.RunesDir())
	if err != nil {
		return fmt.Errorf("discovering runes: %w", err)
	}

	if len(plugins) == 0 {
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No runes installed.")
		return nil
	}

	var hadError bool
	for _, p := range plugins {
		result, updateErr := plugin.Update(cmd.Context(), p.Manifest.Name, config.RunesDir())
		if updateErr != nil {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "✗ %s: %v\n", p.Manifest.Name, updateErr)
			hadError = true
			continue
		}
		printUpdateResult(cmd.OutOrStdout(), result)
	}

	if hadError {
		return fmt.Errorf("one or more runes failed to update")
	}
	return nil
}

func printUpdateResult(w io.Writer, r *plugin.UpdateResult) {
	switch {
	case r.Skipped:
		_, _ = fmt.Fprintf(w, "⊘ %s: skipped (no updatable source)\n", r.Name)
	case r.UpToDate:
		_, _ = fmt.Fprintf(w, "✓ %s: already up-to-date (v%s)\n", r.Name, r.OldVersion)
	default:
		_, _ = fmt.Fprintf(w, "✓ %s: updated v%s → v%s\n", r.Name, r.OldVersion, r.NewVersion)
	}
}

// --- enable / disable ---

func newRuneEnableCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "enable <name>",
		Short:             "Enable a disabled rune",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeRuneNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := plugin.SetEnabled(config.RunesDir(), args[0], true); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "✓ Rune %q enabled\n", args[0])
			return nil
		},
	}
}

func newRuneDisableCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "disable <name>",
		Short:             "Disable a rune without removing it",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeRuneNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := plugin.SetEnabled(config.RunesDir(), args[0], false); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "✓ Rune %q disabled\n", args[0])
			return nil
		},
	}
}

// --- completion ---

func completeRuneNames(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	plugins, err := discoverRunesFn()
	if err != nil || len(plugins) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	names := make([]string, 0, len(plugins))
	for _, p := range plugins {
		names = append(names, p.Manifest.Name+"\t"+p.Manifest.ShortDescription)
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
