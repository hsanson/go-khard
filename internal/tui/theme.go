package tui

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

//go:embed go-khard.toml.tpl
var themeTemplate []byte

const managedTemplatePrefix = "# go-khard managed theme template v"

func installThemeTemplate(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = file.Write(themeTemplate)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		return err
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	old, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(old, []byte(managedTemplatePrefix)) || bytes.Equal(old, themeTemplate) {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".go-khard-theme-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err = file.Chmod(info.Mode().Perm()); err == nil {
		_, err = file.Write(themeTemplate)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(info, current) {
		return nil
	}
	return os.Rename(file.Name(), path)
}

func personalTheme(path string) (themeStyles, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return themeStyles{}, false, nil
	}
	if err != nil {
		return themeStyles{}, false, fmt.Errorf("read personal theme %s: %w", path, err)
	}
	palette, err := parseOmarchyPalette(data)
	if err != nil {
		return themeStyles{}, false, fmt.Errorf("invalid personal theme %s: %w", path, err)
	}
	return stylesFromOmarchyPalette(palette), true, nil
}

type themeLoadStatus uint8

const (
	themeMissing themeLoadStatus = iota
	themeInvalid
	themeValid
)

var omarchyColorKeys = [...]string{
	"accent",
	"selection",
	"muted",
	"background",
	"dark_background",
	"darker_background",
	"lighter_background",
	"foreground",
	"dark_foreground",
	"light_foreground",
	"bright_foreground",
	"active_border_color",
	"active_tab_background",
	"red",
	"yellow",
	"orange",
	"green",
	"cyan",
	"blue",
	"magenta",
	"brown",
	"bright_red",
	"bright_yellow",
	"bright_green",
	"bright_cyan",
	"bright_blue",
	"bright_magenta",
}

type omarchyPalette map[string]string

type themeStyles struct {
	styles    Styles
	formTheme *huh.Theme
}

type themeStylesMsg struct {
	theme themeStyles
}

func defaultInteractiveTheme() themeStyles {
	return themeStyles{styles: DefaultStyles(), formTheme: huh.ThemeCharm()}
}

func readThemeStyles(path string) (themeStyles, themeLoadStatus, [sha256.Size]byte) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return themeStyles{}, themeMissing, [sha256.Size]byte{}
	}
	if err != nil {
		return themeStyles{}, themeInvalid, [sha256.Size]byte{}
	}
	palette, err := parseOmarchyPalette(data)
	if err != nil {
		return themeStyles{}, themeInvalid, [sha256.Size]byte{}
	}
	return stylesFromOmarchyPalette(palette), themeValid, sha256.Sum256(data)
}

func parseOmarchyPalette(data []byte) (omarchyPalette, error) {
	palette := make(omarchyPalette, len(omarchyColorKeys))
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, raw, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("invalid palette line %q", line)
		}
		key = strings.TrimSpace(key)
		if !isOmarchyColorKey(key) {
			continue
		}
		if _, exists := palette[key]; exists {
			return nil, fmt.Errorf("duplicate palette color %q", key)
		}
		value, err := parseOmarchyColorValue(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("invalid palette color %q: %w", key, err)
		}
		palette[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	for _, key := range omarchyColorKeys {
		if palette[key] == "" {
			return nil, fmt.Errorf("missing palette color %q", key)
		}
	}
	return palette, nil
}

func isOmarchyColorKey(key string) bool {
	for _, candidate := range omarchyColorKeys {
		if key == candidate {
			return true
		}
	}
	return false
}

func parseOmarchyColorValue(raw string) (string, error) {
	if len(raw) < 2 || raw[0] != '"' && raw[0] != '\'' {
		return "", errors.New("expected a quoted color")
	}
	quote := raw[0]
	end := strings.IndexByte(raw[1:], quote)
	if end < 0 {
		return "", errors.New("unterminated quoted color")
	}
	value := raw[1 : end+1]
	rest := strings.TrimSpace(raw[end+2:])
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return "", errors.New("unexpected content after color")
	}
	if len(value) != 7 || value[0] != '#' {
		return "", errors.New("expected #RRGGBB")
	}
	if _, err := strconv.ParseUint(value[1:], 16, 24); err != nil {
		return "", errors.New("expected #RRGGBB")
	}
	return value, nil
}

func stylesFromOmarchyPalette(p omarchyPalette) themeStyles {
	color := func(key string) lipgloss.Color { return lipgloss.Color(p[key]) }
	styles := Styles{
		Container:       lipgloss.NewStyle().Foreground(color("foreground")).Padding(1, 1),
		MainPanel:       lipgloss.NewStyle().Foreground(color("foreground")).Border(lipgloss.RoundedBorder()).BorderForeground(color("muted")).Padding(0, 1),
		FocusedPanel:    lipgloss.NewStyle().Foreground(color("foreground")).Border(lipgloss.RoundedBorder()).BorderForeground(color("accent")).Padding(0, 1),
		PanelTitle:      lipgloss.NewStyle().Bold(true).Foreground(color("accent")),
		Accent:          lipgloss.NewStyle().Foreground(color("accent")).Bold(true),
		Subtle:          lipgloss.NewStyle().Foreground(color("muted")),
		Error:           lipgloss.NewStyle().Foreground(color("red")).Bold(true),
		Success:         lipgloss.NewStyle().Foreground(color("green")).Bold(true),
		Value:           lipgloss.NewStyle().Foreground(color("light_foreground")),
		Disabled:        lipgloss.NewStyle().Foreground(color("dark_foreground")),
		SelectedRow:     lipgloss.NewStyle().Background(color("selection")).Foreground(color("foreground")).Bold(true),
		Focus:           lipgloss.NewStyle().Background(color("accent")).Foreground(color("darker_background")).Bold(true),
		Overlay:         lipgloss.NewStyle().Foreground(color("foreground")).Border(lipgloss.RoundedBorder()).BorderForeground(color("active_border_color")).Padding(1, 2),
		HelpOverlay:     lipgloss.NewStyle().Foreground(color("foreground")).Border(lipgloss.RoundedBorder()).BorderForeground(color("active_border_color")).Padding(1, 2),
		PrimaryButton:   lipgloss.NewStyle().Foreground(color("foreground")).Background(color("lighter_background")).Bold(true).Padding(0, 1),
		SecondaryButton: lipgloss.NewStyle().Foreground(color("foreground")).Background(color("lighter_background")).Bold(true).Padding(0, 1),
		FocusedButton:   lipgloss.NewStyle().Foreground(color("darker_background")).Background(color("active_tab_background")).Bold(true).Padding(0, 1),
		DangerButton:    lipgloss.NewStyle().Foreground(color("bright_red")).Background(color("lighter_background")).Bold(true).Padding(0, 1),
		FocusedDanger:   lipgloss.NewStyle().Foreground(color("darker_background")).Background(color("bright_red")).Bold(true).Padding(0, 1),
	}
	return themeStyles{styles: styles, formTheme: formThemeFromOmarchyPalette(p)}
}

func formThemeFromOmarchyPalette(p omarchyPalette) *huh.Theme {
	color := func(key string) lipgloss.Color { return lipgloss.Color(p[key]) }
	theme := huh.ThemeBase()

	theme.Form.Base = theme.Form.Base.Foreground(color("foreground"))
	theme.Focused.Base = theme.Focused.Base.BorderForeground(color("active_border_color"))
	theme.Focused.Card = theme.Focused.Base
	theme.Focused.Title = theme.Focused.Title.Foreground(color("accent")).Bold(true)
	theme.Focused.NoteTitle = theme.Focused.NoteTitle.Foreground(color("accent")).Bold(true)
	theme.Focused.Description = theme.Focused.Description.Foreground(color("muted"))
	theme.Focused.ErrorIndicator = theme.Focused.ErrorIndicator.Foreground(color("red"))
	theme.Focused.ErrorMessage = theme.Focused.ErrorMessage.Foreground(color("red"))
	theme.Focused.SelectSelector = theme.Focused.SelectSelector.Foreground(color("accent"))
	theme.Focused.NextIndicator = theme.Focused.NextIndicator.Foreground(color("accent"))
	theme.Focused.PrevIndicator = theme.Focused.PrevIndicator.Foreground(color("accent"))
	theme.Focused.Option = theme.Focused.Option.Foreground(color("foreground"))
	theme.Focused.Directory = theme.Focused.Directory.Foreground(color("cyan"))
	theme.Focused.File = theme.Focused.File.Foreground(color("foreground"))
	theme.Focused.MultiSelectSelector = theme.Focused.MultiSelectSelector.Foreground(color("accent"))
	theme.Focused.SelectedOption = theme.Focused.SelectedOption.Foreground(color("green"))
	theme.Focused.SelectedPrefix = theme.Focused.SelectedPrefix.Foreground(color("bright_green"))
	theme.Focused.UnselectedOption = theme.Focused.UnselectedOption.Foreground(color("foreground"))
	theme.Focused.UnselectedPrefix = theme.Focused.UnselectedPrefix.Foreground(color("muted"))
	theme.Focused.FocusedButton = theme.Focused.FocusedButton.Foreground(color("darker_background")).Background(color("active_tab_background")).Bold(true)
	theme.Focused.BlurredButton = theme.Focused.BlurredButton.Foreground(color("foreground")).Background(color("lighter_background"))
	theme.Focused.Next = theme.Focused.FocusedButton
	theme.Focused.TextInput.Cursor = theme.Focused.TextInput.Cursor.Foreground(color("bright_yellow"))
	theme.Focused.TextInput.CursorText = theme.Focused.TextInput.CursorText.Foreground(color("darker_background"))
	theme.Focused.TextInput.Placeholder = theme.Focused.TextInput.Placeholder.Foreground(color("muted"))
	theme.Focused.TextInput.Prompt = theme.Focused.TextInput.Prompt.Foreground(color("accent"))
	theme.Focused.TextInput.Text = theme.Focused.TextInput.Text.Foreground(color("foreground"))

	theme.Blurred = theme.Focused
	theme.Blurred.Base = theme.Blurred.Base.BorderStyle(lipgloss.HiddenBorder()).BorderForeground(color("muted"))
	theme.Blurred.Card = theme.Blurred.Base
	theme.Blurred.Title = theme.Blurred.Title.Foreground(color("dark_foreground"))
	theme.Blurred.NoteTitle = theme.Blurred.NoteTitle.Foreground(color("dark_foreground"))
	theme.Blurred.NextIndicator = lipgloss.NewStyle()
	theme.Blurred.PrevIndicator = lipgloss.NewStyle()
	theme.Group.Base = theme.Group.Base.Foreground(color("foreground"))
	theme.Group.Title = theme.Focused.Title
	theme.Group.Description = theme.Focused.Description
	theme.Help.ShortKey = theme.Help.ShortKey.Foreground(color("accent"))
	theme.Help.ShortDesc = theme.Help.ShortDesc.Foreground(color("muted"))
	theme.Help.FullKey = theme.Help.FullKey.Foreground(color("accent"))
	theme.Help.FullDesc = theme.Help.FullDesc.Foreground(color("muted"))
	theme.Help.FullSeparator = theme.Help.FullSeparator.Foreground(color("active_border_color"))
	theme.Help.ShortSeparator = theme.Help.ShortSeparator.Foreground(color("active_border_color"))
	theme.Help.Ellipsis = theme.Help.Ellipsis.Foreground(color("muted"))
	return theme
}
