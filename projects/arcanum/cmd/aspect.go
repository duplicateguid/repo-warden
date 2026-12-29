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

var discoverAspectsFn = func() ([]*plugin.DiscoveredAspect, error) {
	return plugin.DiscoverAspects(config.AspectsDir())
}

func newAspectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "aspect",
		Short: "Manage arcanum aspect plugins (visual/UI)",
		Long: `Install, update, list, and remove arcanum aspect plugins.

Aspects extend the dashboard with widgets, detail pane tabs, animation layers, and themes.
Each aspect is installed in the arcanum aspects directory with an aspect.yaml manifest.`,
	}

	cmd.AddCommand(newAspectInstallCmd())
	cmd.AddCommand(newAspectRemoveCmd())
	cmd.AddCommand(newAspectListCmd())
	cmd.AddCommand(newAspectInfoCmd())
	cmd.AddCommand(newAspectUpdateCmd())
	cmd.AddCommand(newAspectEnableCmd())
	cmd.AddCommand(newAspectDisableCmd())

	return cmd
}

// --- install ---

func newAspectInstallCmd() *cobra.Command {
	var (
		force      bool
		fromSource string
		branch     string
	)

	cmd := &cobra.Command{
		Use:   "install <source>",
		Short: "Install an aspect plugin",
		Long: `Install an aspect from a GitHub shorthand (org/repo), git URL, or local path.

Use --from-source to clone a monorepo and install from projects/<name>/ subdirectory.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			source := args[0]
			opts := plugin.InstallOpts{
				Force:      force,
				FromSource: fromSource,
				Branch:     branch,
			}

			manifest, err := plugin.InstallAspect(cmd.Context(), source, config.AspectsDir(), opts)
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Installed aspect %q (v%s)\n", manifest.Name, manifest.Version)
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Force reinstall over existing")
	cmd.Flags().StringVar(&fromSource, "from-source", "", "Clone a monorepo and install from projects/<name>/ subdir")
	cmd.Flags().StringVar(&branch, "branch", "", "Git branch/tag to use with --from-source (default: main)")

	return cmd
}

// --- remove ---

func newAspectRemoveCmd() *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove an installed aspect",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeAspectNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !yes {
				confirmed, err := confirmRemoval(cmd, "aspect", name)
				if err != nil || !confirmed {
					return err
				}
			}

			if err := plugin.Remove(name, config.AspectsDir()); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed aspect %q\n", name)
			return nil
		},
	}

	cmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")
	return cmd
}

// --- list ---

func newAspectListCmd() *cobra.Command {
	var jsonOut bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List installed aspects",
		RunE: func(cmd *cobra.Command, _ []string) error {
			aspects, err := discoverAspectsFn()
			if err != nil {
				return err
			}

			if len(aspects) == 0 {
				fmt.Println("No aspects installed.")
				return nil
			}

			if jsonOut {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(aspects)
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tVERSION\tTYPE\tENABLED\tDESCRIPTION")
			for _, a := range aspects {
				m := a.Manifest
				enabled := "yes"
				if !m.IsEnabled() {
					enabled = "no"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", m.Name, m.Version, m.Type, enabled, m.ShortDescription)
			}
			return w.Flush()
		},
	}

	cmd.Flags().BoolVar(&jsonOut, "json", false, "Output as JSON")
	return cmd
}

// --- info ---

func newAspectInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <name>",
		Short: "Show aspect details",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeAspectNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			aspects, err := discoverAspectsFn()
			if err != nil {
				return err
			}

			for _, a := range aspects {
				if a.Manifest.Name == name {
					return printAspectInfo(cmd.OutOrStdout(), a)
				}
			}

			return fmt.Errorf("aspect %q not found", name)
		},
	}
}

func printAspectInfo(w io.Writer, a *plugin.DiscoveredAspect) error {
	m := a.Manifest
	fmt.Fprintf(w, "Name:        %s\n", m.Name)
	fmt.Fprintf(w, "Version:     %s\n", m.Version)
	fmt.Fprintf(w, "Type:        %s\n", m.Type)
	fmt.Fprintf(w, "Description: %s\n", m.ShortDescription)
	if m.LongDescription != "" {
		fmt.Fprintf(w, "\n%s\n", m.LongDescription)
	}
	if m.Author != "" {
		fmt.Fprintf(w, "Author:      %s\n", m.Author)
	}
	if m.Homepage != "" {
		fmt.Fprintf(w, "Homepage:    %s\n", m.Homepage)
	}
	fmt.Fprintf(w, "Entrypoint:  %s\n", m.Entrypoint)
	fmt.Fprintf(w, "Enabled:     %v\n", m.IsEnabled())
	fmt.Fprintf(w, "Directory:   %s\n", a.Dir)

	if len(m.Tabs) > 0 {
		fmt.Fprintln(w, "\nTabs:")
		for _, tab := range m.Tabs {
			icon := ""
			if tab.Icon != "" {
				icon = " (" + tab.Icon + ")"
			}
			fmt.Fprintf(w, "  - %s: %s%s\n", tab.ID, tab.Label, icon)
		}
	}

	if m.Source != nil {
		fmt.Fprintf(w, "\nSource: %s", m.Source.Type)
		if m.Source.URL != "" {
			fmt.Fprintf(w, " %s", m.Source.URL)
		}
		fmt.Fprintln(w)
	}

	if len(m.Examples) > 0 {
		fmt.Fprintln(w, "\nExamples:")
		for _, ex := range m.Examples {
			fmt.Fprintf(w, singleLineFormat, ex)
		}
	}

	return nil
}

// --- update ---

func newAspectUpdateCmd() *cobra.Command {
	var all bool

	cmd := &cobra.Command{
		Use:   "update [name]",
		Short: "Update an installed aspect",
		Args:  cobra.MaximumNArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeAspectNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if all {
				return updateAllAspects(cmd)
			}
			if len(args) == 0 {
				return fmt.Errorf("specify an aspect name or use --all")
			}
			return updateSingleAspect(cmd, args[0])
		},
	}

	cmd.Flags().BoolVar(&all, "all", false, "Update all installed aspects")
	return cmd
}

func updateSingleAspect(cmd *cobra.Command, name string) error {
	result, err := plugin.UpdateAspect(cmd.Context(), name, config.AspectsDir())
	if err != nil {
		return err
	}
	printAspectUpdateResult(cmd.OutOrStdout(), result)
	return nil
}

func updateAllAspects(cmd *cobra.Command) error {
	aspects, err := discoverAspectsFn()
	if err != nil {
		return err
	}
	if len(aspects) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No aspects installed.")
		return nil
	}

	var errs []string
	for _, a := range aspects {
		result, err := plugin.UpdateAspect(cmd.Context(), a.Manifest.Name, config.AspectsDir())
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", a.Manifest.Name, err))
			continue
		}
		printAspectUpdateResult(cmd.OutOrStdout(), result)
	}

	if len(errs) > 0 {
		return fmt.Errorf("some aspects failed to update:\n  %s", strings.Join(errs, "\n  "))
	}
	return nil
}

func printAspectUpdateResult(w io.Writer, r *plugin.UpdateResult) {
	if r.Skipped {
		fmt.Fprintf(w, "%s: skipped (no source info)\n", r.Name)
		return
	}
	if r.UpToDate {
		fmt.Fprintf(w, "%s: already up to date (v%s)\n", r.Name, r.OldVersion)
		return
	}
	fmt.Fprintf(w, "%s: updated v%s → v%s\n", r.Name, r.OldVersion, r.NewVersion)
}

// --- enable ---

func newAspectEnableCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "enable <name>",
		Short: "Enable a disabled aspect",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeAspectNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := plugin.SetAspectEnabled(config.AspectsDir(), name, true); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Enabled aspect %q\n", name)
			return nil
		},
	}
}

// --- disable ---

func newAspectDisableCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "disable <name>",
		Short: "Disable an aspect without removing it",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeAspectNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if err := plugin.SetAspectEnabled(config.AspectsDir(), name, false); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Disabled aspect %q\n", name)
			return nil
		},
	}
}

func completeAspectNames() []string {
	aspects, err := discoverAspectsFn()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(aspects))
	for _, a := range aspects {
		names = append(names, a.Manifest.Name)
	}
	return names
}
