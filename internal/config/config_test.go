package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadCreatesAppAndReadsSharedCollections(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	if got, want := CalendarsPath(), filepath.Join(home, "go-khal", "calendars.toml"); got != want {
		t.Fatalf("shared calendars path = %q, want %q", got, want)
	}
	cfg, err := LoadDefault()
	if err != nil || len(cfg.Addressbooks()) != 0 {
		t.Fatalf("empty config = %#v, %v", cfg, err)
	}
	if _, err := os.Stat(DefaultPath()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CalendarsPath()); !os.IsNotExist(err) {
		t.Fatalf("missing shared config created: %v", err)
	}
	writeTestFile(t, DefaultPath(), "[contact_types]\nphone = [\"satellite\"]\n")
	book := filepath.Join(home, "contacts")
	writeTestFile(t, CalendarsPath(), "[[calendars]]\npath = "+quote(book)+"\ntype = [\"events\", \"contacts\", \"tasks\"]\nname = \"Family\"\nreadonly = true\naddresses = [\"me@example.org\"]\n")
	cfg, err = LoadDefault()
	if err != nil {
		t.Fatal(err)
	}
	if books := cfg.Addressbooks(); len(books) != 1 || books[0].Name() != "Family" || !books[0].Readonly || !reflect.DeepEqual(books[0].Types, []string{"events", "contacts", "tasks"}) || !reflect.DeepEqual(books[0].Addresses, []string{"me@example.org"}) {
		t.Fatalf("addressbooks = %#v", books)
	}
	if got := cfg.PhoneTypes(); got[len(got)-1] != "satellite" {
		t.Fatalf("types = %#v", got)
	}
}

func TestAddressbookNameUsesMetadataUnlessOverridden(t *testing.T) {
	dir := t.TempDir()
	book := filepath.Join(dir, "contacts")
	writeTestFile(t, filepath.Join(book, ".displayname"), "Metadata name\n")
	path := filepath.Join(dir, "calendars.toml")
	writeTestFile(t, path, "[[calendars]]\npath = "+quote(book)+"\ntype = \"contacts\"\n")
	cfg := Default()
	if err := cfg.LoadCalendars(path); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Addressbooks()[0].Name(); got != "Metadata name" {
		t.Fatalf("addressbook name = %q, want metadata", got)
	}
	writeTestFile(t, path, "[[calendars]]\npath = "+quote(book)+"\ntype = \"contacts\"\nname = \"Custom name\"\n")
	if err := cfg.LoadCalendars(path); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Addressbooks()[0].Name(); got != "Custom name" {
		t.Fatalf("addressbook name = %q, want override", got)
	}
}

func TestSharedCollectionsValidationAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "calendars.toml")
	book := filepath.Join(dir, "mixed")
	for _, raw := range []string{
		"[[calendars]]\npath = \"relative\"\ntype = \"contacts\"\n",
		"[[calendars]]\npath = " + quote(book) + "\ntype = []\n",
		"[[calendars]]\npath = " + quote(book) + "\ntype = \"birthdays\"\n",
		"[[calendars]]\npath = " + quote(book) + "\ntype = [\"contacts\", 1]\n",
		"[[calendars]]\npath = " + quote(book) + "\ntype = \"contacts\"\n[[calendars]]\npath = " + quote(book+"/..//mixed") + "\ntype = \"events\"\n",
	} {
		writeTestFile(t, path, raw)
		if err := Default().LoadCalendars(path); err == nil {
			t.Fatalf("accepted malformed collection: %s", raw)
		}
	}
	source := Source{Path: book, Types: []string{"contacts", "events", "tasks"}, DisplayName: "Mixed", Color: "#ff00aa", Readonly: true, Addresses: []string{"a@example.org"}}
	if err := SaveCalendars(path, []Source{source}); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	if err := cfg.LoadCalendars(path); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 1 || !reflect.DeepEqual(cfg.Sources[0].Types, source.Types) || cfg.Sources[0].Color != source.Color || !cfg.Sources[0].Readonly {
		t.Fatalf("round trip = %#v", cfg.Sources)
	}
}

func TestImportUpsertsAndPreservesKhal(t *testing.T) {
	dir := t.TempDir()
	mixed := filepath.Join(dir, "mixed")
	if err := os.MkdirAll(mixed, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(mixed, "person.vcf"), "BEGIN:VCARD\nEND:VCARD\n")
	writeTestFile(t, filepath.Join(mixed, "meeting.ics"), "BEGIN:VCALENDAR\nEND:VCALENDAR\n")
	vdir, app, shared, khal := filepath.Join(dir, "vdir"), filepath.Join(dir, "config.toml"), filepath.Join(dir, "calendars.toml"), filepath.Join(dir, "khal")
	writeTestFile(t, vdir, "[storage local]\ntype = filesystem\npath = "+quote(mixed)+"\n")
	if err := SaveCalendars(shared, []Source{{Path: mixed, Types: []string{"contacts", "events", "tasks"}, DisplayName: "Mine", Readonly: true, Color: "#ff0000", Addresses: []string{"a@example.com"}}}); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, khal, "# top comment\n[locale]\ntimeformat = %H:%M\n[calendars]\n[[Old]]\npath = "+mixed+"\ntype = birthdays\n# keep me\n[[Old Calendar]]\npath = "+mixed+"\ntype = calendar\npriority = 3\n# calendar note\n[[Unmatched]]\npath = /tmp/elsewhere\ntype = calendar\n[go-khal]\nold = value\n# trailing note\n")
	if err := ImportVdirsyncer(vdir, app, shared, khal); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	if err := cfg.LoadCalendars(shared); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 1 || cfg.Sources[0].DisplayName != "Mine" || !cfg.Sources[0].Readonly || cfg.Sources[0].Color != "#ff0000" || len(cfg.Sources[0].Types) != 3 {
		t.Fatalf("upsert = %#v", cfg.Sources)
	}
	out, err := os.ReadFile(khal)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# top comment", "timeformat = %H:%M", "[[Unmatched]]", "# keep me", "priority = 3", "# calendar note", "# trailing note", "type = birthdays", "type = calendar", "readonly = True"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	if strings.Contains(string(out), "[go-khal]") || strings.Count(string(out), "path = "+quote(mixed)) != 2 {
		t.Fatalf("generated output = %s", out)
	}
	if err := ImportVdirsyncer(vdir, app, shared, khal); err != nil {
		t.Fatal(err)
	}
	cfg = Default()
	if err := cfg.LoadCalendars(shared); err != nil || len(cfg.Sources) != 1 {
		t.Fatalf("idempotent import = %#v, %v", cfg, err)
	}
}

func TestImportRejectsEmptyAndMalformedKhalWithoutWrites(t *testing.T) {
	dir := t.TempDir()
	vdir, app, shared, khal := filepath.Join(dir, "vdir"), filepath.Join(dir, "app"), filepath.Join(dir, "shared"), filepath.Join(dir, "khal")
	writeTestFile(t, vdir, "[storage remote]\ntype = caldav\n")
	if err := ImportVdirsyncer(vdir, app, shared, khal); err == nil {
		t.Fatal("accepted empty discovery")
	}
	if _, err := os.Stat(app); !os.IsNotExist(err) {
		t.Fatalf("app created: %v", err)
	}
	mixed := filepath.Join(dir, "mixed")
	writeTestFile(t, filepath.Join(mixed, "a.vcf"), "BEGIN:VCARD\nEND:VCARD\n")
	writeTestFile(t, vdir, "[storage local]\ntype = filesystem\npath = "+quote(mixed)+"\n")
	writeTestFile(t, khal, "[calendars\nbroken line\n")
	if err := ImportVdirsyncer(vdir, app, shared, khal); err == nil {
		t.Fatal("accepted malformed khal")
	}
	for _, path := range []string{app, shared} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s modified: %v", path, err)
		}
	}
}

func TestConfiguredContactTypesExtendDefaults(t *testing.T) {
	cfg := Default()
	cfg.ContactTypes.Phone = []string{"satellite", "HOME"}
	cfg.ContactTypes.Email = []string{"school"}
	if got := cfg.PhoneTypes(); got[len(got)-1] != "satellite" {
		t.Fatalf("PhoneTypes() = %#v", got)
	}
	if got := cfg.EmailTypes(); got[len(got)-1] != "school" {
		t.Fatalf("EmailTypes() = %#v", got)
	}
}

func TestImportDiscoversEmptyTypedCollectionAndMixedStorages(t *testing.T) {
	dir := t.TempDir()
	mixed := filepath.Join(dir, "mixed")
	if err := os.MkdirAll(mixed, 0o755); err != nil {
		t.Fatal(err)
	}
	vdir := filepath.Join(dir, "vdir")
	writeTestFile(t, vdir, "[storage contacts]\ntype = filesystem\npath = "+quote(mixed)+"\nfileext = .vcf\n\n[storage calendar]\ntype = filesystem\npath = "+quote(mixed)+"\nfileext = .ics\n")
	app, shared, khal := filepath.Join(dir, "app"), filepath.Join(dir, "shared"), filepath.Join(dir, "khal")
	if err := ImportVdirsyncer(vdir, app, shared, khal); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	if err := cfg.LoadCalendars(shared); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sources) != 1 || !reflect.DeepEqual(cfg.Sources[0].Types, []string{"contacts", "events", "tasks"}) {
		t.Fatalf("discovery = %#v", cfg.Sources)
	}
	data, err := os.ReadFile(khal)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "path = "+quote(mixed)) != 2 {
		t.Fatalf("mixed khal export = %s", data)
	}
	if _, err := os.Stat(app); err != nil {
		t.Fatal(err)
	}
}

func quote(value string) string { return `"` + value + `"` }
func writeTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
