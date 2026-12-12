package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestTemplateInstallationPreservesUserFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "themed", "go-khard.toml.tpl")
	if err := installThemeTemplate(path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, themeTemplate) {
		t.Fatalf("installed template = %q, %v", data, err)
	}
	if err := os.WriteFile(path, []byte(managedTemplatePrefix+"1\nold\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installThemeTemplate(path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, themeTemplate) {
		t.Fatalf("updated template = %q, %v", data, err)
	}
	if err := os.WriteFile(path, []byte("personal template\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installThemeTemplate(path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "personal template\n" {
		t.Fatalf("personal template changed: %q, %v", data, err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("untouched"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := installThemeTemplate(path); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "untouched" {
		t.Fatalf("symlink target changed: %q, %v", data, err)
	}
}

func TestPersonalThemePrecedenceAndInvalidStartup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	generated := filepath.Join(home, ".local", "state", "omarchy", "current", "theme", "go-khard.toml")
	if err := os.MkdirAll(filepath.Dir(generated), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generated, []byte(testOmarchyPalette("#654321")), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config", "go-khard", "theme.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(testOmarchyPalette("#aabbcc")), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &model{}
	if err := m.initTheme(); err != nil {
		t.Fatal(err)
	}
	if m.themeMonitor != nil || styleForeground(m.styles.Accent) != "#aabbcc" {
		t.Fatal("personal theme did not take precedence and disable generated-file watching")
	}
	if err := os.WriteFile(path, []byte("accent = \"invalid\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (&model{}).initTheme(); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("invalid personal theme error = %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := (&model{}).initTheme(); err != nil {
		t.Fatalf("missing personal theme should use generated/default: %v", err)
	}
}

func TestTemplateRendersCompletePalette(t *testing.T) {
	rendered := strings.NewReplacer(
		"{{ accent }}", "#123456", "{{ selection }}", "#234567",
		"{{ muted }}", "#345678", "{{ background }}", "#456789",
		"{{ foreground }}", "#56789a", "{{ color8 }}", "#6789ab",
		"{{ color1 }}", "#789abc", "{{ color2 }}", "#89abcd",
		"{{ color3 }}", "#9abcde", "{{ color4 }}", "#abcdef",
		"{{ color5 }}", "#bcdef0", "{{ color6 }}", "#cdef01",
		"{{ dark_background }}", "#def012",
	).Replace(string(themeTemplate))
	palette, err := parseOmarchyPalette([]byte(rendered))
	if err != nil {
		t.Fatalf("rendered template is not a complete palette: %v", err)
	}
	theme := stylesFromOmarchyPalette(palette)
	if styleBorderForeground(theme.styles.FocusedPanel) != "#123456" ||
		styleBorderForeground(theme.styles.MainPanel) != "#345678" ||
		styleBorderForeground(theme.styles.Overlay) != "#6789ab" ||
		styleForeground(theme.styles.PanelTitle) != "#123456" ||
		styleForeground(theme.styles.SelectedRow) != "#56789a" ||
		styleBackground(theme.styles.SelectedRow) != "#234567" ||
		styleForeground(theme.formTheme.Help.ShortKey) != "#123456" {
		t.Fatal("rendered template did not map Yazi colors to workspace and form roles")
	}
}

func TestParseOmarchyPalette(t *testing.T) {
	palette, err := parseOmarchyPalette([]byte(testOmarchyPalette("#123456")))
	if err != nil {
		t.Fatalf("parse valid palette: %v", err)
	}
	if palette["accent"] != "#123456" {
		t.Fatalf("accent = %q, want #123456", palette["accent"])
	}
	theme := stylesFromOmarchyPalette(palette)
	if got := styleForeground(theme.styles.Accent); got != "#123456" {
		t.Fatalf("accent style = %q, want #123456", got)
	}

	missing := strings.Replace(testOmarchyPalette("#123456"), "accent = \"#123456\"\n", "", 1)
	if _, err := parseOmarchyPalette([]byte(missing)); err == nil {
		t.Fatal("palette without accent was accepted")
	}
	invalid := strings.Replace(testOmarchyPalette("#123456"), "accent = \"#123456\"", "accent = \"blue\"", 1)
	if _, err := parseOmarchyPalette([]byte(invalid)); err == nil {
		t.Fatal("palette with non-hex accent was accepted")
	}
}

func TestApplyThemeUpdatesSharedFormTheme(t *testing.T) {
	m := &model{}
	m.applyTheme(defaultInteractiveTheme())
	formTheme := m.formTheme

	palette, err := parseOmarchyPalette([]byte(testOmarchyPalette("#123456")))
	if err != nil {
		t.Fatal(err)
	}
	m.applyTheme(stylesFromOmarchyPalette(palette))

	if m.formTheme != formTheme {
		t.Fatal("theme reload replaced the shared form theme pointer")
	}
	if got := styleForeground(m.formTheme.Focused.Title); got != "#123456" {
		t.Fatalf("form title accent = %q, want #123456", got)
	}
	if got := styleForeground(m.search.PromptStyle); got != "#123456" {
		t.Fatalf("search prompt accent = %q, want #123456", got)
	}
}

func TestWorkspaceStylesMatchGoKhalStates(t *testing.T) {
	palette, err := parseOmarchyPalette([]byte(testOmarchyPalette("#123456")))
	if err != nil {
		t.Fatal(err)
	}
	theme := stylesFromOmarchyPalette(palette)
	buttons := []struct {
		name                   string
		style                  lipgloss.Style
		foreground, background string
	}{
		{"themed primary", theme.styles.PrimaryButton, "#d6e2ee", "#1b2d40"},
		{"themed secondary", theme.styles.SecondaryButton, "#d6e2ee", "#1b2d40"},
		{"themed focused", theme.styles.FocusedButton, "#0b1216", "#6fb8e3"},
		{"themed danger", theme.styles.DangerButton, "#73a6cb", "#1b2d40"},
		{"themed focused danger", theme.styles.FocusedDanger, "#0b1216", "#73a6cb"},
		{"fallback primary", DefaultStyles().PrimaryButton, "230", "238"},
		{"fallback secondary", DefaultStyles().SecondaryButton, "230", "238"},
		{"fallback focused", DefaultStyles().FocusedButton, "230", "117"},
		{"fallback danger", DefaultStyles().DangerButton, "196", "238"},
		{"fallback focused danger", DefaultStyles().FocusedDanger, "233", "196"},
	}
	for _, button := range buttons {
		t.Run(button.name, func(t *testing.T) {
			if got := styleForeground(button.style); got != button.foreground {
				t.Errorf("foreground = %q, want %q", got, button.foreground)
			}
			if got := styleBackground(button.style); got != button.background {
				t.Errorf("background = %q, want %q", got, button.background)
			}
		})
	}
	for _, panel := range []struct {
		name  string
		style lipgloss.Style
		want  string
	}{
		{"themed inactive", theme.styles.MainPanel, "#304860"},
		{"themed focused", theme.styles.FocusedPanel, "#123456"},
		{"themed overlay", theme.styles.Overlay, "#f2fcff"},
		{"themed form", theme.formTheme.Focused.Base, "#f2fcff"},
		{"fallback inactive", DefaultStyles().MainPanel, "240"},
		{"fallback focused", DefaultStyles().FocusedPanel, "117"},
	} {
		t.Run(panel.name, func(t *testing.T) {
			if got := styleBorderForeground(panel.style); got != panel.want {
				t.Fatalf("border color = %q, want %q", got, panel.want)
			}
		})
	}
}

func TestOmarchySurfacesUseTerminalDefaultBackground(t *testing.T) {
	palette, err := parseOmarchyPalette([]byte(testOmarchyPalette("#123456")))
	if err != nil {
		t.Fatal(err)
	}
	theme := stylesFromOmarchyPalette(palette)
	for name, style := range map[string]lipgloss.Style{
		"container": theme.styles.Container,
		"panel":     theme.styles.MainPanel,
		"focused":   theme.styles.FocusedPanel,
		"overlay":   theme.styles.Overlay,
		"help":      theme.styles.HelpOverlay,
	} {
		if _, transparent := style.GetBackground().(lipgloss.NoColor); !transparent {
			t.Errorf("%s surface sets an explicit background", name)
		}
	}
	if _, transparent := theme.formTheme.Form.Base.GetBackground().(lipgloss.NoColor); !transparent {
		t.Error("form surface sets an explicit background")
	}
}

func styleForeground(style lipgloss.Style) string {
	color, _ := style.GetForeground().(lipgloss.Color)
	return string(color)
}

func styleBackground(style lipgloss.Style) string {
	color, _ := style.GetBackground().(lipgloss.Color)
	return string(color)
}

func styleBorderForeground(style lipgloss.Style) string {
	color, _ := style.GetBorderTopForeground().(lipgloss.Color)
	return string(color)
}

func testOmarchyPalette(accent string) string {
	return `mode = "dark"
accent = "` + accent + `"
selection = "#243d56"
muted = "#304860"
background = "#16242d"
dark_background = "#101b21"
darker_background = "#0b1216"
lighter_background = "#1b2d40"
foreground = "#d6e2ee"
dark_foreground = "#4d86b0"
light_foreground = "#d6e2ee"
bright_foreground = "#f2fcff"
active_border_color = "#f2fcff"
active_tab_background = "#6fb8e3"
red = "#4d86b0"
yellow = "#6fa4c9"
orange = "#8bc9eb"
green = "#5e95bc"
cyan = "#b4e4f6"
blue = "#6fb8e3"
magenta = "#8bc9eb"
brown = "#456475"
bright_red = "#73a6cb"
bright_yellow = "#9dcae5"
bright_green = "#86b7d8"
bright_cyan = "#d1eef8"
bright_blue = "#f2fcff"
bright_magenta = "#b1d8ee"
future_key = "ignored"
`
}
