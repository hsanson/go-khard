package contact

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/emersion/go-vcard"
	"github.com/hsanson/go-khard/internal/config"
)

func TestSaveLoadAndDelete(t *testing.T) {
	dir := t.TempDir()
	book := config.Source{Path: dir, Type: "addressbook", DisplayName: "Personal"}
	store := NewStore(&config.Config{Sources: []config.Source{book}})
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada Lovelace")
	card.AddValue(vcard.FieldEmail, "ada@example.net")
	path, err := store.Save(card, book, "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Ext(path) != ".vcf" {
		t.Fatalf("unexpected path %q", path)
	}
	got, err := store.Load()
	if err != nil || len(got) != 1 {
		t.Fatalf("Load() = %v, %v", got, err)
	}
	if got[0].Name() != "Ada Lovelace" || got[0].Emails()[0] != "ada@example.net" {
		t.Fatalf("unexpected contact: %#v", got[0])
	}
	if err := store.Delete(got[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("contact still exists: %v", err)
	}
}
func TestReadonlyAndTypeRestrictionsPreserveContacts(t *testing.T) {
	dir := t.TempDir()
	readonly := config.Source{Path: filepath.Join(dir, "readonly"), Types: []string{"contacts"}, Readonly: true}
	events := config.Source{Path: filepath.Join(dir, "events"), Types: []string{"events"}}
	writable := config.Source{Path: filepath.Join(dir, "writable"), Types: []string{"contacts"}}
	store := NewStore(&config.Config{Sources: []config.Source{readonly, events, writable}})
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada")
	card.AddValue("X-CUSTOM", "preserved")
	for _, book := range []config.Source{readonly, events} {
		if _, err := store.Save(card, book, ""); err == nil {
			t.Fatalf("saved into restricted %s", book.Path)
		}
		if _, err := os.Stat(book.Path); !os.IsNotExist(err) {
			t.Fatalf("created restricted folder: %v", err)
		}
	}
	path, err := store.Save(card, writable, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(Contact{Path: path, Book: readonly}); err == nil {
		t.Fatal("deleted read-only contact")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lost writable contact: %v", err)
	}
	loaded, err := store.Load()
	if err != nil || len(loaded) != 1 || loaded[0].Card.Value("X-CUSTOM") != "preserved" {
		t.Fatalf("round trip = %#v, %v", loaded, err)
	}
	if _, err := store.Save(Clone(loaded[0].Card), writable, path); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.Load()
	if err != nil || len(loaded) != 1 || loaded[0].Card.Value("X-CUSTOM") != "preserved" {
		t.Fatalf("edited round trip = %#v, %v", loaded, err)
	}
}

func TestMergeListsAndConflicts(t *testing.T) {
	a, b := make(vcard.Card), make(vcard.Card)
	a.SetValue(vcard.FieldFormattedName, "Ada L.")
	a.AddValue(vcard.FieldEmail, "ada@one.example")
	b.SetValue(vcard.FieldFormattedName, "Ada Lovelace")
	b.AddValue(vcard.FieldEmail, "ada@two.example")
	a.AddValue(vcard.FieldOrganization, "Engine Society;Research")
	b.AddValue(vcard.FieldOrganization, "Royal Society;Mathematics")
	a.AddValue("X-JABBER", "ada@chat.example")
	b.AddValue("X-JABBER", "lovelace@chat.example")
	conflicts := Conflicts([]vcard.Card{a, b})
	if len(conflicts[vcard.FieldFormattedName]) != 2 {
		t.Fatalf("missing name conflict: %#v", conflicts)
	}
	merged := Merge([]vcard.Card{a, b}, map[string]string{vcard.FieldFormattedName: "Ada Lovelace"})
	if merged.Value(vcard.FieldFormattedName) != "Ada Lovelace" || len(merged.Values(vcard.FieldEmail)) != 2 ||
		len(merged.Values(vcard.FieldOrganization)) != 2 || len(merged.Values("X-JABBER")) != 2 {
		t.Fatalf("bad merge: %#v", merged)
	}
	if merged.Value(vcard.FieldUID) == "" {
		t.Fatal("merged contact has no UID")
	}
}

func TestSimilarContactsMatchesNamesAndEmailLocalParts(t *testing.T) {
	cardByName := make(vcard.Card)
	cardByName.SetValue(vcard.FieldFormattedName, "Ada Byron")
	cardByName.AddValue(vcard.FieldEmail, "ada@old.example")
	cardByEmail := make(vcard.Card)
	cardByEmail.SetValue(vcard.FieldFormattedName, "Countess Lovelace")
	cardByEmail.AddValue(vcard.FieldEmail, "other@example.net")
	unrelated := make(vcard.Card)
	unrelated.SetValue(vcard.FieldFormattedName, "Grace Hopper")
	unrelated.AddValue(vcard.FieldEmail, "grace@example.net")

	got := SimilarContacts([]Contact{{Card: cardByName}, {Card: cardByEmail}, {Card: unrelated}}, "Ada Lovelace", "ada@example.net")
	if len(got) != 2 || got[0].Name() != "Ada Byron" || got[1].Name() != "Countess Lovelace" {
		t.Fatalf("SimilarContacts() = %#v", got)
	}
}

func TestMergeResolvesNameComponentsAndSingletons(t *testing.T) {
	a, b := make(vcard.Card), make(vcard.Card)
	a.SetName(&vcard.Name{GivenName: "Alex", FamilyName: "Sanson"})
	b.SetName(&vcard.Name{GivenName: "Alejandro", FamilyName: "Sanson", HonorificSuffix: "Jr."})
	a.SetValue(vcard.FieldBirthday, "20100119")
	b.SetValue(vcard.FieldBirthday, "2010-01-19")
	conflicts := Conflicts([]vcard.Card{a, b})
	if got := conflicts["name-first"]; len(got) != 2 {
		t.Fatalf("first-name conflicts = %#v", got)
	}
	if _, exists := conflicts["name-last"]; exists {
		t.Fatalf("equal last names reported as conflict: %#v", conflicts)
	}
	if _, exists := conflicts[vcard.FieldBirthday]; exists {
		t.Fatalf("equivalent birthdays reported as conflict: %#v", conflicts)
	}
	merged := Merge([]vcard.Card{a, b}, map[string]string{"name-first": "Alejandro"})
	if got := merged.Name(); got.GivenName != "Alejandro" || got.FamilyName != "Sanson" || got.HonorificSuffix != "Jr." {
		t.Fatalf("merged name = %#v", got)
	}
}

func TestDeathDateMergeNormalizesOnlyStandardDate(t *testing.T) {
	a, b := make(vcard.Card), make(vcard.Card)
	a.SetValue("DEATHDATE", "20100119")
	b.SetValue("DEATHDATE", "2010-01-19")
	a.SetValue("X-DEATHDATE", "legacy")
	b.SetValue("X-DEATHDATE", "other")
	conflicts := Conflicts([]vcard.Card{a, b})
	if _, exists := conflicts["DEATHDATE"]; exists {
		t.Fatalf("equivalent death dates conflict: %#v", conflicts)
	}
	if _, exists := conflicts["X-DEATHDATE"]; exists {
		t.Fatalf("private list property reported as scalar conflict: %#v", conflicts)
	}
	merged := Merge([]vcard.Card{a, b}, nil)
	if got := merged.Value("DEATHDATE"); got != "2010-01-19" {
		t.Fatalf("merged death date = %q", got)
	}
	if got := merged.Values("X-DEATHDATE"); len(got) != 2 || got[0] != "legacy" || got[1] != "other" {
		t.Fatalf("private death dates = %#v", got)
	}
	a.SetValue("DEATHDATE", "text=unknown")
	b.SetValue("DEATHDATE", "2024-01-02T03:04:05Z")
	if got := Conflicts([]vcard.Card{a, b})["DEATHDATE"]; len(got) != 2 {
		t.Fatalf("distinct death date values = %#v", got)
	}
	if got := Merge([]vcard.Card{a, b}, map[string]string{"DEATHDATE": "2024-01-02T03:04:05Z"}).Value("DEATHDATE"); got != "2024-01-02T03:04:05Z" {
		t.Fatalf("chosen date-time = %q", got)
	}
}

func TestPreferredContactValuesUseTypeScoreAndAlphabeticalTieBreak(t *testing.T) {
	card := make(vcard.Card)
	card.Add(vcard.FieldEmail, typedField("z-custom@example.net", "school"))
	card.Add(vcard.FieldEmail, typedField("home@example.net", "home"))
	card.Add(vcard.FieldEmail, typedField("work@example.net", "work"))
	card.Add(vcard.FieldEmail, typedField("preferred@example.net", "pref"))
	card.Add(vcard.FieldTelephone, typedField("+81-work", "work"))
	card.Add(vcard.FieldTelephone, typedField("+81-cell-z", "cell"))
	card.Add(vcard.FieldTelephone, typedField("+81-cell-a", "cell"))
	card.Add(vcard.FieldTelephone, typedField("+81-fax", "fax"))
	entry := Contact{Card: card}
	if got := entry.PreferredEmail(); got != "preferred@example.net" {
		t.Fatalf("PreferredEmail() = %q", got)
	}
	if got := entry.PreferredPhone(); got != "+81-cell-a" {
		t.Fatalf("PreferredPhone() = %q", got)
	}
}

func TestContactFieldScoreAddsMultipleTypes(t *testing.T) {
	field := typedField("number", "pref", "fax", "work")
	if got, want := contactFieldScore(field), 80; got != want {
		t.Fatalf("contactFieldScore() = %d, want %d", got, want)
	}
}

func typedField(value string, types ...string) *vcard.Field {
	return &vcard.Field{Value: value, Params: vcard.Params{vcard.ParamType: types}}
}
