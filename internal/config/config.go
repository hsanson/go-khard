package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Source is a collection shared with go-khal. Type is the contact-facing
// classification; Types retains all collection capabilities for serialization.
type Source struct {
	Path         string
	Type         string
	Types        []string
	DisplayName  string
	MetadataName string
	Color        string
	Readonly     bool
	Addresses    []string
}

func (s Source) HasType(kind string) bool {
	for _, value := range s.Types {
		if value == kind {
			return true
		}
	}
	return kind == "contacts" && s.Type == "addressbook"
}

type Config struct {
	Sources      []Source
	ContactTypes ContactTypes `toml:"contact_types"`
}

type ContactTypes struct {
	Phone   []string `toml:"phone"`
	Email   []string `toml:"email"`
	Address []string `toml:"address"`
}

func configHome() string {
	if home := os.Getenv("XDG_CONFIG_HOME"); home != "" {
		return home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".config"
	}
	return filepath.Join(home, ".config")
}

func DefaultPath() string   { return filepath.Join(configHome(), "go-khard", "config.toml") }
func CalendarsPath() string { return filepath.Join(configHome(), "go-khal", "calendars.toml") }
func DefaultKhalPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "khal", "config")
	}
	return filepath.Join(home, ".config", "khal", "config")
}

func Default() *Config { return &Config{} }

func LoadDefault() (*Config, error) { return Load(DefaultPath(), CalendarsPath()) }

func Load(path string, calendarsPath ...string) (*Config, error) {
	shared := CalendarsPath()
	if len(calendarsPath) > 0 {
		shared = calendarsPath[0]
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			err = os.WriteFile(path, []byte("# go-khard contact editor settings\n[contact_types]\n"), 0o644)
		}
		if err != nil {
			return nil, fmt.Errorf("create config %s: %w", path, err)
		}
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg := Default()
	if _, err := toml.Decode(string(data), cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := cfg.LoadCalendars(shared); err != nil {
		return nil, err
	}
	return cfg, nil
}

type collectionFile struct {
	Calendars []collection `toml:"calendars"`
}
type collection struct {
	Path      string      `toml:"path"`
	Type      interface{} `toml:"type"`
	Name      string      `toml:"name,omitempty"`
	Color     string      `toml:"color,omitempty"`
	Readonly  bool        `toml:"readonly,omitempty"`
	Addresses []string    `toml:"addresses,omitempty"`
}

func (c *Config) LoadCalendars(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c.Sources = nil
		return nil
	}
	if err != nil {
		return fmt.Errorf("read calendars %s: %w", path, err)
	}
	var file collectionFile
	if _, err := toml.Decode(string(data), &file); err != nil {
		return fmt.Errorf("parse calendars %s: %w", path, err)
	}
	c.Sources = nil
	seen := make(map[string]bool)
	for i, item := range file.Calendars {
		types, err := collectionTypes(item.Type)
		if err != nil {
			return fmt.Errorf("calendar %d: %w", i+1, err)
		}
		if item.Path == "" || !filepath.IsAbs(item.Path) {
			return fmt.Errorf("calendar %d: path must be absolute", i+1)
		}
		clean := filepath.Clean(item.Path)
		if seen[clean] {
			return fmt.Errorf("calendar %d: duplicate path %s", i+1, clean)
		}
		seen[clean] = true
		source := Source{Path: clean, Types: types, DisplayName: item.Name, Color: item.Color, Readonly: item.Readonly, Addresses: item.Addresses}
		if source.DisplayName == "" && source.HasType("contacts") {
			for _, file := range []string{"displayname", ".displayname"} {
				data, err := os.ReadFile(filepath.Join(source.Path, file))
				if err == nil && strings.TrimSpace(string(data)) != "" {
					source.MetadataName = strings.TrimSpace(string(data))
					break
				}
			}
		}
		if source.HasType("contacts") {
			source.Type = "addressbook"
		}
		c.Sources = append(c.Sources, source)
	}
	return nil
}

func collectionTypes(value interface{}) ([]string, error) {
	var types []string
	switch v := value.(type) {
	case string:
		types = []string{v}
	case []string:
		types = v
	case []interface{}:
		for _, item := range v {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("type entries must be strings")
			}
			types = append(types, text)
		}
	default:
		return nil, fmt.Errorf("type must be a string or array")
	}
	if len(types) == 0 {
		return nil, fmt.Errorf("type cannot be empty")
	}
	seen := map[string]bool{}
	for _, kind := range types {
		if kind != "contacts" && kind != "events" && kind != "tasks" {
			return nil, fmt.Errorf("invalid type %q", kind)
		}
		if seen[kind] {
			return nil, fmt.Errorf("duplicate type %q", kind)
		}
		seen[kind] = true
	}
	return types, nil
}

func SaveCalendars(path string, sources []Source) error {
	file := collectionFile{}
	seen := map[string]bool{}
	for i, source := range sources {
		if source.Path == "" || !filepath.IsAbs(source.Path) || seen[filepath.Clean(source.Path)] {
			return fmt.Errorf("calendar %d: path must be unique and absolute", i+1)
		}
		seen[filepath.Clean(source.Path)] = true
		types := source.Types
		if len(types) == 0 && source.Type == "addressbook" {
			types = []string{"contacts"}
		}
		if _, err := collectionTypes(typeValue(types)); err != nil {
			return fmt.Errorf("calendar %d: %w", i+1, err)
		}
		file.Calendars = append(file.Calendars, collection{
			Path: filepath.Clean(source.Path), Type: typeValue(types), Name: source.DisplayName,
			Color: source.Color, Readonly: source.Readonly, Addresses: source.Addresses,
		})
	}
	var out bytes.Buffer
	if err := toml.NewEncoder(&out).Encode(file); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func typeValue(types []string) interface{} {
	if len(types) == 1 {
		return types[0]
	}
	return types
}

func (s Source) Name() string {
	if s.DisplayName != "" {
		return s.DisplayName
	}
	if s.MetadataName != "" {
		return s.MetadataName
	}
	return filepath.Base(s.Path)
}

func (c *Config) Addressbooks() []Source {
	var out []Source
	for _, source := range c.Sources {
		if source.HasType("contacts") {
			out = append(out, source)
		}
	}
	return out
}

func (c *Config) PhoneTypes() []string {
	return typeList([]string{"cell", "home", "work", "voice", "fax", "pager", "pref"}, c.ContactTypes.Phone)
}
func (c *Config) EmailTypes() []string {
	return typeList([]string{"home", "work", "internet", "pref"}, c.ContactTypes.Email)
}
func (c *Config) AddressTypes() []string {
	return typeList([]string{"home", "work", "pref"}, c.ContactTypes.Address)
}
func typeList(standard, configured []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, values := range [][]string{standard, configured} {
		for _, value := range values {
			value = strings.ToLower(strings.TrimSpace(value))
			if value != "" && !seen[value] {
				seen[value] = true
				out = append(out, value)
			}
		}
	}
	return out
}
