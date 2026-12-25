package cmd

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"udit.ca/arcanum/internal/codex"
	"udit.ca/arcanum/internal/config"
)

func newCodexCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "codex",
		Short: "Browse and search the arcanum plugin registry",
		Long: `The Codex is the arcanum plugin registry. Use it to discover, search,
and install runes, aspects, and cantrips.`,
	}

	cmd.AddCommand(newCodexListCmd())
	cmd.AddCommand(newCodexSearchCmd())
	cmd.AddCommand(newCodexInfoCmd())

	return cmd
}

// loadCodexIndex loads the embedded registry, falling back to remote if
// a custom source is configured.
func loadCodexIndex() (*codex.CodexIndex, error) {
	cfg, err := config.Load()
	if err != nil || cfg.Codex.Source == "" {
		return codex.LoadIndex()
	}
	return codex.FetchIndex(cfg.Codex.Source)
}

// codexEntryType returns "rune", "aspect", or "cantrip" for display.
func codexEntryType(e codex.CodexEntry, idx *codex.CodexIndex) string {
	for _, r := range idx.Runes {
		if r.Name == e.Name {
			return "rune"
		}
	}
	for _, a := range idx.Aspects {
		if a.Name == e.Name {
			return "aspect"
		}
	}
	return "cantrip"
}

func newCodexListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all plugins in the codex",
		RunE: func(cmd *cobra.Command, _ []string) error {
			idx, err := loadCodexIndex()
			if err != nil {
				return err
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(w, "TYPE\tNAME\tDESCRIPTION\tAUTHOR\tTAGS")

			entries := codex.AllEntries(idx)
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })

			for _, e := range entries {
				tags := strings.Join(e.Tags, ", ")
				_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", codexEntryType(e, idx), e.Name, e.Description, e.Author, tags)
			}
			return w.Flush()
		},
	}
}

func newCodexSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search the codex by name, description, or tags",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			idx, err := loadCodexIndex()
			if err != nil {
				return err
			}

			results := codex.Search(idx, args[0])
			if len(results) == 0 {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "No matches for %q\n", args[0])
				return nil
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(w, "TYPE\tNAME\tDESCRIPTION\tSOURCE")
			for _, e := range results {
				_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", codexEntryType(e, idx), e.Name, e.Description, e.Source)
			}
			return w.Flush()
		},
	}
}

func newCodexInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info <name>",
		Short: "Show details for a codex entry",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			idx, err := loadCodexIndex()
			if err != nil {
				return err
			}

			entry, err := codex.Resolve(idx, args[0])
			if err != nil {
				return err
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "Name:        %s\n", entry.Name)
			_, _ = fmt.Fprintf(out, "Description: %s\n", entry.Description)
			_, _ = fmt.Fprintf(out, "Author:      %s\n", entry.Author)
			_, _ = fmt.Fprintf(out, "Source:      %s\n", entry.Source)
			if entry.Type != "" {
				_, _ = fmt.Fprintf(out, "Type:        %s\n", entry.Type)
			}
			if len(entry.Tags) > 0 {
				_, _ = fmt.Fprintf(out, "Tags:        %s\n", strings.Join(entry.Tags, ", "))
			}
			if entry.Homepage != "" {
				_, _ = fmt.Fprintf(out, "Homepage:    %s\n", entry.Homepage)
			}

			return nil
		},
	}
}
