package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

func DefaultVdirsyncerPath() string { return filepath.Join(configHome(), "vdirsyncer", "config") }

// ImportVdirsyncer upserts discovered collections. Existing collection metadata
// stays authoritative, and an invalid khal file is rejected before any writes.
func ImportVdirsyncer(vdirPath, appPath, sharedPath, khalPath string) error {
	found, err := discoverVdirsyncer(vdirPath)
	if err != nil {
		return err
	}
	if len(found) == 0 {
		return errors.New("no vdirsyncer collections found")
	}
	cfg := Default()
	if err := cfg.LoadCalendars(sharedPath); err != nil {
		return err
	}
	byPath := map[string]int{}
	for i, source := range cfg.Sources {
		byPath[source.Path] = i
	}
	for _, source := range found {
		if _, ok := byPath[source.Path]; !ok {
			byPath[source.Path] = len(cfg.Sources)
			cfg.Sources = append(cfg.Sources, source)
		}
	}
	old, err := os.ReadFile(khalPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read khal config: %w", err)
	}
	export, err := khalOutput(old, cfg.Sources)
	if err != nil {
		return fmt.Errorf("parse khal config %s: %w", khalPath, err)
	}
	// Validate the app file before changing either collection or khal output.
	if data, err := os.ReadFile(appPath); err == nil {
		var app Config
		if _, err := toml.Decode(string(data), &app); err != nil {
			return fmt.Errorf("parse config %s: %w", appPath, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := SaveCalendars(sharedPath, cfg.Sources); err != nil {
		return err
	}
	if _, err := os.Stat(appPath); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(appPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(appPath, []byte("# go-khard contact editor settings\n[contact_types]\n"), 0o644); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(khalPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(khalPath, []byte(export), 0o644)
}

func discoverVdirsyncer(path string) ([]Source, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read vdirsyncer config %s: %w", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	sections := khalSections(lines)
	found := []Source{}
	byPath := map[string]int{}
	for _, section := range sections {
		if section.level != 1 || !strings.HasPrefix(strings.ToLower(section.name), "storage ") {
			continue
		}
		values := khalValues(lines, section)
		if !strings.EqualFold(values["type"], "filesystem") {
			continue
		}
		root, err := expandConfigPath(values["path"])
		if err != nil {
			return nil, fmt.Errorf("storage %s: %w", section.name, err)
		}
		fileext := strings.ToLower(values["fileext"])
		if fileext != "" && fileext != ".vcf" && fileext != ".ics" {
			continue
		}
		before := len(found)
		err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, walkErr error) error {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if ext != ".ics" && ext != ".vcf" {
				return nil
			}
			if fileext != "" && ext != fileext {
				return nil
			}
			folder := filepath.Dir(file)
			index, ok := byPath[folder]
			if !ok {
				index = len(found)
				byPath[folder] = index
				found = append(found, Source{Path: folder})
			}
			kinds := []string{"contacts"}
			if ext == ".ics" {
				kinds = []string{"events", "tasks"}
			}
			for _, kind := range kinds {
				if !found[index].HasType(kind) {
					found[index].Types = append(found[index].Types, kind)
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("discover %s: %w", root, err)
		}
		if len(found) == before && fileext != "" {
			if info, err := os.Stat(root); err == nil && info.IsDir() {
				source := Source{Path: root, Types: []string{"contacts"}}
				if fileext == ".ics" {
					source.Types = []string{"events", "tasks"}
				}
				if index, ok := byPath[root]; ok {
					for _, kind := range source.Types {
						if !found[index].HasType(kind) {
							found[index].Types = append(found[index].Types, kind)
						}
					}
				} else {
					byPath[root] = len(found)
					found = append(found, source)
				}
			}
		}
	}
	return found, nil
}

func khalOutput(data []byte, sources []Source) (string, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	sections := khalSections(lines)
	// Never rewrite a file whose sections or assignments cannot be identified.
	inTriple := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if inTriple != "" {
			if strings.Count(line, inTriple)%2 == 1 {
				inTriple = ""
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if _, raw, ok := parseAssignment(line); ok {
			value := strings.TrimSpace(raw)
			for _, triple := range []string{`"""`, `'''`} {
				if strings.HasPrefix(value, triple) && strings.Count(value, triple)%2 == 1 {
					inTriple = triple
				}
			}
			if inTriple == "" {
				value = strings.TrimSpace(stripInlineComment(raw))
				if len(value) > 0 && (value[0] == '"' || value[0] == '\'') &&
					(len(value) < 2 || value[len(value)-1] != value[0]) {
					return "", fmt.Errorf("unterminated quoted value %q", line)
				}
			}
			continue
		}
		if _, _, ok := parseSectionHeader(line); !ok {
			return "", fmt.Errorf("malformed line %q", line)
		}
	}
	if inTriple != "" {
		return "", errors.New("unterminated multiline value")
	}
	byPath := map[string]Source{}
	for _, source := range sources {
		byPath[source.Path] = source
	}
	remove := make([]bool, len(lines))
	keep := map[string]map[string][]string{}
	calendarAt := -1
	usedNames := map[string]bool{}
	for _, section := range sections {
		if section.level == 1 && strings.EqualFold(section.name, "calendars") {
			calendarAt = section.end
		}
		if section.level == 1 && strings.EqualFold(section.name, "go-khal") {
			for i := section.start; i < section.end; i++ {
				trimmed := strings.TrimSpace(lines[i])
				remove[i] = trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, ";")
			}
		}
		if section.level != 2 || !strings.EqualFold(section.parent, "calendars") {
			continue
		}
		values := khalValues(lines, section)
		if values["path"] == "" {
			return "", fmt.Errorf("calendar %q: path is required", section.name)
		}
		if _, err := parseINIBool(values["readonly"]); err != nil {
			return "", fmt.Errorf("calendar %q: %w", section.name, err)
		}
		kind := strings.ToLower(values["type"])
		if kind == "" {
			kind = "calendar"
		}
		if kind != "calendar" && kind != "birthdays" {
			continue
		}
		path, err := expandConfigPath(values["path"])
		if err != nil || byPath[path].Path == "" {
			continue
		}
		if keep[path] == nil {
			keep[path] = map[string][]string{}
		}
		if _, exists := keep[path][kind]; !exists {
			for _, line := range lines[section.start+1 : section.end] {
				key, _, ok := parseAssignment(line)
				if !ok || (key != "path" && key != "type" && key != "readonly") {
					keep[path][kind] = append(keep[path][kind], line)
				}
			}
		}
		for i := section.start; i < section.end; i++ {
			remove[i] = true
		}
	}
	for _, section := range sections {
		if section.level == 2 && strings.EqualFold(section.parent, "calendars") && !remove[section.start] {
			usedNames[strings.ToLower(section.name)] = true
		}
	}
	var result []string
	inserted := false
	appendManaged := func() {
		for _, source := range sources {
			kinds := []string{}
			if source.HasType("contacts") {
				kinds = append(kinds, "birthdays")
			}
			if source.HasType("events") || source.HasType("tasks") {
				kinds = append(kinds, "calendar")
			}
			for _, kind := range kinds {
				name := source.Name()
				if len(kinds) > 1 {
					name += " " + kind
				}
				base := name
				for suffix := 2; usedNames[strings.ToLower(name)]; suffix++ {
					name = fmt.Sprintf("%s %d", base, suffix)
				}
				usedNames[strings.ToLower(name)] = true
				header := name
				if strings.ContainsAny(header, "]#\r\n") {
					header = strconv.Quote(header)
				}
				result = append(result, "[["+header+"]]", "path = "+strconv.Quote(source.Path), "type = "+kind)
				if source.Readonly {
					result = append(result, "readonly = True")
				}
				result = append(result, keep[source.Path][kind]...)
				result = append(result, "")
			}
		}
	}
	for i, line := range lines {
		if i == calendarAt {
			appendManaged()
			inserted = true
		}
		if !remove[i] {
			result = append(result, line)
		}
	}
	if !inserted {
		result = append(result, "", "[calendars]")
		appendManaged()
	}
	return strings.TrimRight(strings.Join(result, "\n"), "\n") + "\n", nil
}
