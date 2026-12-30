package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/cantrip"
	"udit.ca/arcanum/internal/config"
)

func newCantripCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cantrip",
		Short: "Manage arcanum cantrips (lightweight scripts)",
		Long: `Cantrips are lightweight inline scripts defined in your config.yaml.
They can run shell commands against one or all tracked repos.`,
	}

	cmd.AddCommand(newCantripListCmd())
	cmd.AddCommand(newCantripRunCmd())
	cmd.AddCommand(newCantripAddCmd())
	cmd.AddCommand(newCantripRemoveCmd())
	cmd.AddCommand(newCantripInfoCmd())

	return cmd
}

// --- list ---

func newCantripListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all cantrips",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf(config.ErrLoadFmt, err)
			}

			merged := cantrip.MergeWithCore(cfg.Cantrips)

			if len(merged) == 0 {
				fmt.Println("No cantrips defined. Use 'arc cantrip add' to create one.")
				return nil
			}

			names := make([]string, 0, len(merged))
			for name := range merged {
				names = append(names, name)
			}
			sort.Strings(names)

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(w, "NAME\tSCOPE\tGROUP\tSOURCE\tDESCRIPTION")
			for _, name := range names {
				c := merged[name]
				group := c.Group
				if group == "" {
					group = "-"
				}
				source := "user"
				if c.Core {
					source = "core"
				}
				_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", name, c.Scope, group, source, c.Description)
			}
			return w.Flush()
		},
	}
}

// --- run ---

func newCantripRunCmd() *cobra.Command {
	var (
		repo string
		yes  bool
	)

	cmd := &cobra.Command{
		Use:   "run <name>",
		Short: "Execute a cantrip",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeCantripNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCantrip(cmd, args[0], repo, yes)
		},
	}

	cmd.Flags().StringVar(&repo, "repo", "", "Run against a tracked repo name or a directory path")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Run a cantrip marked confirm without prompting")
	return cmd
}

func runCantrip(cmd *cobra.Command, name, repo string, yes bool) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf(config.ErrLoadFmt, err)
	}

	c, err := resolveCantrip(cfg, name)
	if err != nil {
		return err
	}

	repos, err := targetReposForCantrip(cfg, c, name, repo)
	if err != nil {
		return err
	}
	if len(repos) == 0 {
		fmt.Println("No repos to run against.")
		return nil
	}
	if c.Confirm && !yes && !confirmCantrip(cmd, name, repos) {
		cmd.SilenceUsage = true
		return fmt.Errorf("cantrip %q not run: not confirmed (answer y, or pass --yes)", name)
	}

	printCantripResults(cmd, cantrip.Execute(cmd.Context(), name, c, repos, nil))
	return nil
}

func resolveCantrip(cfg *config.Config, name string) (config.Cantrip, error) {
	if c, ok := cfg.Cantrips[name]; ok {
		return c, nil
	}
	if c, ok := cantrip.CoreCantrips()[name]; ok {
		return c, nil
	}
	return config.Cantrip{}, fmt.Errorf(errCantripNotFound, name)
}

// confirmCantrip lists the targets and asks before running. Anything but a
// yes, including a closed stdin, is a no.
func confirmCantrip(cmd *cobra.Command, name string, repos []string) bool {
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(out, "Cantrip %q will run in:\n", name)
	for _, repo := range repos {
		_, _ = fmt.Fprintf(out, singleLineFormat, repo)
	}
	_, _ = fmt.Fprint(out, "Continue? [y/N] ")

	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// repoFlagPath resolves --repo: a tracked repository by name or path, else an
// existing directory.
func repoFlagPath(cfg *config.Config, repo string) (string, error) {
	if tracked := cfg.FindRepo(repo); tracked != "" {
		return tracked, nil
	}
	abs, err := filepath.Abs(config.ExpandPath(repo))
	if err != nil {
		return "", fmt.Errorf("resolving %q: %w", repo, err)
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return "", fmt.Errorf("repository %q is neither a tracked repo nor a directory", repo)
	}
	return abs, nil
}

func targetReposForCantrip(cfg *config.Config, c config.Cantrip, name, repo string) ([]string, error) {
	if repo != "" {
		path, err := repoFlagPath(cfg, repo)
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}
	if c.Scope == "all" {
		return cfg.RepoPaths(), nil
	}
	return nil, fmt.Errorf("cantrip %q has scope 'single' — use --repo to specify the target", name)
}

func printCantripResults(cmd *cobra.Command, results []cantrip.Result) {
	for _, r := range results {
		output := strings.TrimSpace(r.Output)
		if output == "" {
			output = r.Error
		}
		if r.ExitCode == 0 {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "✓ %s — %s\n", filepath.Base(r.Repo), output)
			continue
		}
		_, _ = fmt.Fprintf(cmd.OutOrStderr(), "✗ %s (exit %d) — %s\n", filepath.Base(r.Repo), r.ExitCode, output)
	}
}

// --- add ---

func newCantripAddCmd() *cobra.Command {
	var (
		description string
		run         string
		scope       string
		group       string
		output      string
		condition   string
		confirm     bool
		repos       string
	)

	cmd := &cobra.Command{
		Use:   "add <name>",
		Short: "Add a new cantrip to config",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			name := args[0]
			if strings.ContainsAny(name, " \t") {
				return fmt.Errorf("cantrip name must not contain spaces: %q", name)
			}
			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf(config.ErrLoadFmt, err)
			}

			if cfg.Cantrips == nil {
				cfg.Cantrips = make(map[string]config.Cantrip)
			}
			if cantripExists(cfg.Cantrips, name) {
				return fmt.Errorf("cantrip %q already exists", name)
			}

			if run == "" {
				return fmt.Errorf("--run is required")
			}
			if scope == "" {
				scope = "single"
			}

			added := config.Cantrip{
				Description: description,
				Run:         run,
				Scope:       scope,
				Group:       group,
				Output:      output,
				Condition:   condition,
				Confirm:     confirm,
				Repos:       repos,
			}
			if err := cantrip.ValidateCantrip(added); err != nil {
				return err
			}
			cfg.Cantrips[name] = added

			if err := config.Save(cfg); err != nil {
				return fmt.Errorf("saving config: %w", err)
			}

			fmt.Printf("Cantrip %q added.\n", name)
			return nil
		},
	}

	cmd.Flags().StringVar(&description, "description", "", "Cantrip description")
	cmd.Flags().StringVar(&run, "run", "", "Shell command to execute (required)")
	cmd.Flags().StringVar(&scope, "scope", "single", "Execution scope: 'all' or 'single'")
	cmd.Flags().StringVar(&group, "group", "", "UI grouping label")
	cmd.Flags().StringVar(&output, "output", "silent", "Output mode: 'silent' or 'terminal'")
	cmd.Flags().StringVar(&condition, "condition", "", "Condition command (exit 0 = available)")
	cmd.Flags().BoolVar(&confirm, "confirm", false, "Require confirmation before running")
	cmd.Flags().StringVar(&repos, "repos", "", "Glob filter on repo names")

	return cmd
}

// --- remove ---

func newCantripRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a cantrip from config",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeCantripNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(_ *cobra.Command, args []string) error {
			name := args[0]

			// Refuse to remove core cantrips.
			if cantrip.CoreCantrips()[name].Core {
				return fmt.Errorf("cantrip %q is a core cantrip and cannot be removed.\n"+
					"To override it, use: arc cantrip add %s --run '...'", name, name)
			}

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf(config.ErrLoadFmt, err)
			}

			if cfg.Cantrips == nil {
				return fmt.Errorf(errCantripNotFound, name)
			}
			if !cantripExists(cfg.Cantrips, name) {
				return fmt.Errorf(errCantripNotFound, name)
			}

			delete(cfg.Cantrips, name)

			if err := config.Save(cfg); err != nil {
				return fmt.Errorf("saving config: %w", err)
			}

			fmt.Printf("Cantrip %q removed.\n", name)
			return nil
		},
	}
}

func cantripExists(cantrips map[string]config.Cantrip, name string) bool {
	_, exists := cantrips[name]
	return exists
}

// --- info ---

func newCantripInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <name>",
		Short: "Show cantrip details",
		Args:  cobra.ExactArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return completeCantripNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return showCantripInfo(cmd, args[0])
		},
	}
}

func showCantripInfo(cmd *cobra.Command, name string) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf(config.ErrLoadFmt, err)
	}

	merged := cantrip.MergeWithCore(cfg.Cantrips)
	c, ok := merged[name]
	if !ok {
		return fmt.Errorf(errCantripNotFound, name)
	}

	writeCantripInfo(cmd.OutOrStdout(), name, c)
	return nil
}

func writeCantripInfo(out io.Writer, name string, c config.Cantrip) {
	_, _ = fmt.Fprintf(out, "Name:        %s\n", name)
	_, _ = fmt.Fprintf(out, "Description: %s\n", c.Description)
	_, _ = fmt.Fprintf(out, "Run:         %s\n", c.Run)
	_, _ = fmt.Fprintf(out, "Scope:       %s\n", c.Scope)
	printOptionalCantripFields(out, c)
	printCantripSource(out, c.Core)
}

func printOptionalCantripFields(out io.Writer, c config.Cantrip) {
	if c.Group != "" {
		_, _ = fmt.Fprintf(out, "Group:       %s\n", c.Group)
	}
	if c.Output != "" {
		_, _ = fmt.Fprintf(out, "Output:      %s\n", c.Output)
	}
	if c.Trigger != "" {
		_, _ = fmt.Fprintf(out, "Trigger:     %s\n", c.Trigger)
	}
	if c.Ecosystem != "" {
		_, _ = fmt.Fprintf(out, "Ecosystem:   %s\n", c.Ecosystem)
	}
	if c.Condition != "" {
		_, _ = fmt.Fprintf(out, "Condition:   %s\n", c.Condition)
	}
	if c.Confirm {
		_, _ = fmt.Fprintf(out, "Confirm:     yes\n")
	}
	if c.Repos != "" {
		_, _ = fmt.Fprintf(out, "Repos:       %s\n", c.Repos)
	}
}

func printCantripSource(out io.Writer, core bool) {
	if core {
		_, _ = fmt.Fprintf(out, "Source:      core\n")
		return
	}
	_, _ = fmt.Fprintf(out, "Source:      user\n")
}

// completeCantripNames returns cantrip names for shell completion.
func completeCantripNames() []string {
	cfg, err := config.Load()
	if err != nil {
		return nil
	}
	merged := cantrip.MergeWithCore(cfg.Cantrips)
	names := make([]string, 0, len(merged))
	for name := range merged {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
