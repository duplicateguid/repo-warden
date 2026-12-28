package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Appearance config tests
// ---------------------------------------------------------------------------

func TestLoadFrom_AppearanceDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	if err := os.WriteFile(path, []byte("server_port: 8420\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	want := DefaultAppearance()
	if !reflect.DeepEqual(cfg.Appearance, want) {
		t.Errorf("Appearance = %+v, want %+v", cfg.Appearance, want)
	}
}

func TestLoadFrom_AppearanceCustom(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")

	data := "appearance:\n" +
		"  ui_font: inter\n" +
		"  ui_font_size: 18\n" +
		"  code_font: fira-code\n" +
		"  code_font_size: 14\n" +
		"  terminal_font: cascadia-code\n" +
		"  terminal_font_size: 15\n" +
		"  card_font: interface\n" +
		"  card_font_size: 20\n" +
		"  sidebar_icon_size: large\n" +
		"  workspace_width: extra-wide\n" +
		"  density: compact\n" +
		"  card_style: tarot\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}

	want := AppearanceConfig{
		UIFont:           "inter",
		UIFontSize:       18,
		CodeFont:         "fira-code",
		CodeFontSize:     14,
		TerminalFont:     "cascadia-code",
		TerminalFontSize: 15,
		CardFont:         "interface",
		CardFontSize:     20,
		SidebarIconSize:  "large",
		WorkspaceWidth:   "extra-wide",
		Density:          "compact",
		Skin:             SkinTarot,
		CardStyle:        "tarot",
		// Not present in the yaml, so the loaded default (true) is retained.
		ShowVersion: boolPtr(true),
	}
	if !reflect.DeepEqual(cfg.Appearance, want) {
		t.Errorf("Appearance = %+v, want %+v", cfg.Appearance, want)
	}
}

func TestSaveTo_AppearanceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "appearance.yaml")

	original := &Config{
		ServerPort: 8420,
		Appearance: AppearanceConfig{
			UIFont:           "system-mono",
			UIFontSize:       20,
			CodeFont:         "hack",
			CodeFontSize:     12,
			TerminalFont:     "fira-code",
			TerminalFontSize: 11,
			CardFont:         "palatino",
			CardFontSize:     16,
			SidebarIconSize:  "medium",
			WorkspaceWidth:   "wide",
			Density:          "compact",
			Skin:             SkinLedger,
			ShowVersion:      boolPtr(false),
		},
	}

	if err := SaveTo(original, path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	loaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !reflect.DeepEqual(loaded.Appearance, original.Appearance) {
		t.Errorf("Appearance = %+v, want %+v", loaded.Appearance, original.Appearance)
	}
}

const (
	// unlistedSkin is well formed but not a skin the server has heard of.
	unlistedSkin = "star-chart-2"
	// malformedSkin is not shaped like a skin id.
	malformedSkin = "Not A Skin"
)

func TestNormalizeSkin(t *testing.T) {
	longestSkin := "a" + strings.Repeat("b", 31)

	tests := []struct {
		name      string
		skin      string
		cardStyle string
		want      string
	}{
		{"neither set", "", "", DefaultSkin},
		{"ledger skin", SkinLedger, "", SkinLedger},
		{"tarot skin", SkinTarot, "", SkinTarot},
		{"skin outranks tarot card style", SkinLedger, SkinTarot, SkinLedger},
		{"skin outranks ledger card style", SkinTarot, SkinLedger, SkinTarot},
		{"tarot card style", "", SkinTarot, SkinTarot},
		{"ledger card style", "", SkinLedger, SkinLedger},
		{"unknown card style was drawn as ledger", "", "bogus", SkinLedger},
		{"unlisted skin is kept", unlistedSkin, "", unlistedSkin},
		{"unlisted skin outranks card style", unlistedSkin, SkinLedger, unlistedSkin},
		{"single letter", "a", "", "a"},
		{"longest id", longestSkin, "", longestSkin},
		{"too long", longestSkin + "c", "", DefaultSkin},
		{"leading digit", "2tarot", "", DefaultSkin},
		{"leading hyphen", "-tarot", "", DefaultSkin},
		{"underscore", "star_chart", "", DefaultSkin},
		{"trailing newline", SkinLedger + "\n", "", DefaultSkin},
		{"upper case", "Ledger", "", DefaultSkin},
		{"malformed skin falls back to default", malformedSkin, "", DefaultSkin},
		{"malformed skin follows card style", malformedSkin, SkinLedger, SkinLedger},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeSkin(tt.skin, tt.cardStyle); got != tt.want {
				t.Errorf("NormalizeSkin(%q, %q) = %q, want %q", tt.skin, tt.cardStyle, got, tt.want)
			}
		})
	}
}

func TestAppearanceConfig_ReplacedBy(t *testing.T) {
	stored := AppearanceConfig{Skin: SkinLedger, UIFont: "inter"}
	tests := []struct {
		name string
		next AppearanceConfig
		want AppearanceConfig
	}{
		{
			name: "new skin wins",
			next: AppearanceConfig{Skin: SkinTarot},
			want: AppearanceConfig{Skin: SkinTarot},
		},
		{
			name: "skin outranks a card style sent with it",
			next: AppearanceConfig{Skin: SkinTarot, CardStyle: SkinLedger},
			want: AppearanceConfig{Skin: SkinTarot, CardStyle: SkinLedger},
		},
		{
			name: "card style alone sets the skin",
			next: AppearanceConfig{CardStyle: SkinTarot},
			want: AppearanceConfig{Skin: SkinTarot, CardStyle: SkinTarot},
		},
		{
			name: "neither keeps the stored skin and replaces the rest",
			next: AppearanceConfig{Density: "compact"},
			want: AppearanceConfig{Skin: SkinLedger, Density: "compact"},
		},
		{
			name: "unlisted skin is kept",
			next: AppearanceConfig{Skin: unlistedSkin},
			want: AppearanceConfig{Skin: unlistedSkin},
		},
		{
			name: "malformed skin falls back to default",
			next: AppearanceConfig{Skin: malformedSkin},
			want: AppearanceConfig{Skin: DefaultSkin},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stored.ReplacedBy(tt.next); got != tt.want {
				t.Errorf("ReplacedBy(%+v) = %+v, want %+v", tt.next, got, tt.want)
			}
		})
	}
}

func TestLoadFrom_SkinMigration(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		wantSkin  string
		wantStyle string
	}{
		{"no appearance", "server_port: 8420\n", SkinTarot, ""},
		{"empty appearance", "appearance:\n", SkinTarot, ""},
		{"neither key", "appearance:\n  density: compact\n", SkinTarot, ""},
		{"tarot card style", "appearance:\n  card_style: tarot\n", SkinTarot, SkinTarot},
		{"ledger card style", "appearance:\n  card_style: ledger\n", SkinLedger, SkinLedger},
		{"skin only", "appearance:\n  skin: ledger\n", SkinLedger, ""},
		{"skin outranks card style", "appearance:\n  skin: ledger\n  card_style: tarot\n", SkinLedger, SkinTarot},
		{"unlisted skin", "appearance:\n  skin: " + unlistedSkin + "\n", unlistedSkin, ""},
		{"malformed skin", "appearance:\n  skin: " + malformedSkin + "\n", SkinTarot, ""},
		{"empty skin with tarot card style", "appearance:\n  skin: \"\"\n  card_style: tarot\n", SkinTarot, SkinTarot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0o644); err != nil {
				t.Fatal(err)
			}

			cfg, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom: %v", err)
			}
			if cfg.Appearance.Skin != tt.wantSkin {
				t.Errorf("skin = %q, want %q", cfg.Appearance.Skin, tt.wantSkin)
			}
			if cfg.Appearance.CardStyle != tt.wantStyle {
				t.Errorf("card_style = %q, want %q", cfg.Appearance.CardStyle, tt.wantStyle)
			}

			// The settled skin survives a save and a second load.
			if err := SaveTo(cfg, path); err != nil {
				t.Fatalf("SaveTo: %v", err)
			}
			reloaded, err := LoadFrom(path)
			if err != nil {
				t.Fatalf("LoadFrom after save: %v", err)
			}
			if reloaded.Appearance.Skin != tt.wantSkin {
				t.Errorf("reloaded skin = %q, want %q", reloaded.Appearance.Skin, tt.wantSkin)
			}
		})
	}
}

func TestLoadFrom_MissingFileDefaultsToTarot(t *testing.T) {
	cfg, err := LoadFrom(filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if cfg.Theme != "arcanum" {
		t.Errorf("Theme = %q, want arcanum", cfg.Theme)
	}
	if cfg.Appearance.Skin != SkinTarot {
		t.Errorf("skin = %q, want %q", cfg.Appearance.Skin, SkinTarot)
	}
	if cfg.Appearance.CardStyle != "" {
		t.Errorf("card_style = %q, want it unset", cfg.Appearance.CardStyle)
	}
}
