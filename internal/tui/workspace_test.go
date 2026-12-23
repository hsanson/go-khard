package tui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/emersion/go-vcard"
	"github.com/hsanson/go-khard/internal/config"
	"github.com/hsanson/go-khard/internal/contact"
)

func TestContactDetailsShowCompleteReadOnlyContact(t *testing.T) {
	book := config.Source{Path: "/contacts/personal", Type: "addressbook", DisplayName: "Personal", Readonly: true}
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada Lovelace")
	card.SetValue(vcard.FieldBirthday, "18151210")
	card.Add(vcard.FieldEmail, &vcard.Field{
		Value:  "ada@example.test",
		Params: vcard.Params{vcard.ParamType: []string{" HOME ", "Internet", "home", ""}},
	})
	card.Add(vcard.FieldEmail, &vcard.Field{Value: "lovelace@example.test"})
	card.Add(vcard.FieldAddress, &vcard.Field{
		Value:  ";;1 Main Street;London;;;UK",
		Params: vcard.Params{vcard.ParamType: []string{"WORK"}},
	})
	card.Add(vcard.FieldURL, &vcard.Field{Value: "https://example.test"})
	note := "alpha beta gamma delta epsilon zeta eta theta iota kappa finalmarker"
	card.SetValue(vcard.FieldNote, note)
	entry := contact.Contact{Card: card, Path: "/contacts/personal/ada.vcf", Book: book}
	m := &model{visible: []contact.Contact{entry}, contacts: []contact.Contact{entry}, styles: DefaultStyles(), mouse: &mouseState{}}

	view := ansi.Strip(m.contactDetailsView(60, 80, 0, 0))
	for _, want := range []string{
		"Details", "Addressbook", "Personal (Read-only)", "Ada Lovelace", "1815-12-10",
		"Email (home, internet)", "ada@example.test", "lovelace@example.test",
		"Address (work)", "1 Main Street, London, UK", "https://example.test",
		"󰇮 Mail", "󰖟 Open", " Copy", "Note", "Path",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("details do not contain %q:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{"Email 2", "Address 1"} {
		if strings.Contains(view, unwanted) {
			t.Fatalf("details contain obsolete label %q:\n%s", unwanted, view)
		}
	}
	for _, target := range []mouseTarget{mouseDetailMail, mouseDetailOpen, mouseDetailCopy, mousePathCopy} {
		if !hasMouseTarget(m, target) {
			t.Errorf("details have no mouse target %v", target)
		}
	}
	for _, word := range strings.Fields(note) {
		if !strings.Contains(view, word) {
			t.Fatalf("wrapped note lost %q:\n%s", word, view)
		}
	}
	if strings.Contains(view, entry.Path) || strings.Contains(view, "…") {
		t.Fatalf("details expose or truncate the vCard path/note:\n%s", view)
	}
}

func TestContactDetailsWritableAddressbookHasNoReadonlyLabel(t *testing.T) {
	entry := contact.Contact{Book: config.Source{DisplayName: "Work"}}
	m := &model{visible: []contact.Contact{entry}, styles: DefaultStyles()}
	view := ansi.Strip(m.contactDetailsView(60, 10, 0, 0))
	if !strings.Contains(view, "Work") || strings.Contains(view, "Read-only") {
		t.Fatalf("writable details show incorrect addressbook: %s", view)
	}
}

func TestContactDetailsLoadLegacyVCardTypes(t *testing.T) {
	dir := t.TempDir()
	book := config.Source{Path: dir, Type: "addressbook", DisplayName: "Legacy"}
	data := strings.Join([]string{
		"BEGIN:VCARD",
		"VERSION:2.1",
		"FN:Fixture",
		"EMAIL;INTERNET;HOME:fixture@example.test",
		"TEL;CELL;VOICE:+1-555-0100",
		"ADR;HOME:;;1 Main Street;London;;;UK",
		"END:VCARD",
		"",
	}, "\r\n")
	if err := os.WriteFile(filepath.Join(dir, "fixture.vcf"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	store := contact.NewStore(&config.Config{Sources: []config.Source{book}})
	contacts, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 1 {
		t.Fatalf("loaded %d contacts, want 1", len(contacts))
	}
	m := &model{visible: contacts, contacts: contacts, styles: DefaultStyles(), mouse: &mouseState{}}
	view := ansi.Strip(m.contactDetailsView(60, 30, 0, 0))
	for _, want := range []string{
		"Email (internet, home)", "fixture@example.test",
		"Phone (cell, voice)", "+1-555-0100",
		"Address (home)", "1 Main Street, London, UK",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("legacy details do not contain %q:\n%s", want, view)
		}
	}
	if _, err := store.Save(contacts[0].Card, book, contacts[0].Path); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(contacts[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	var emailLine string
	for line := range strings.SplitSeq(string(saved), "\n") {
		if strings.HasPrefix(line, "EMAIL;") {
			emailLine = line
			break
		}
	}
	if !strings.Contains(emailLine, "TYPE=") || !strings.Contains(emailLine, "INTERNET") || !strings.Contains(emailLine, "HOME") {
		t.Fatalf("saved legacy email does not use explicit TYPE parameters: %q", emailLine)
	}
}

func TestMailLauncherIncludesFailureReason(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("xdg-open is Linux-specific")
	}
	dir := t.TempDir()
	opener := filepath.Join(dir, "xdg-open")
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nprintf 'no mailto handler\\n' >&2\nexit 7\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := openSystemTarget("mailto:ada@example.test")
	if err == nil || !strings.Contains(err.Error(), "exit status 7") ||
		!strings.Contains(err.Error(), "no mailto handler") {
		t.Fatalf("mail opener error = %v, want exit status and handler reason", err)
	}
}

func TestDetailActionTargetsRejectInvalidValues(t *testing.T) {
	for _, test := range []struct {
		name   string
		action detailAction
		value  string
		want   string
		valid  bool
	}{
		{name: "email", action: detailActionMail, value: " ada@example.test ", want: "mailto:ada@example.test", valid: true},
		{name: "prefixed email", action: detailActionMail, value: "mailto:ada@example.test"},
		{name: "web page", action: detailActionOpen, value: "https://example.test/path", want: "https://example.test/path", valid: true},
		{name: "uppercase HTTPS", action: detailActionOpen, value: "HTTPS://example.test", want: "HTTPS://example.test", valid: true},
		{name: "bare host", action: detailActionOpen, value: "example.test"},
		{name: "file", action: detailActionOpen, value: "file:///tmp/contact"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := detailActionTarget(test.action, test.value)
			if test.valid && (err != nil || got != test.want) {
				t.Fatalf("detailActionTarget() = %q, %v; want %q", got, err, test.want)
			}
			if !test.valid && err == nil {
				t.Fatalf("detailActionTarget() accepted %q as %q", test.value, got)
			}
		})
	}
	m := &model{styles: DefaultStyles()}
	for _, key := range []string{vcard.FieldEmail, vcard.FieldURL} {
		line, buttons := m.detailFieldActionLine(editorRow{key: key, value: " \t "}, 60)
		if line != "" || len(buttons) != 0 {
			t.Errorf("empty %s field has actions: %q, %#v", key, line, buttons)
		}
	}
}

func TestWorkspacePaneNavigationAndFormOrigin(t *testing.T) {
	book := config.Source{Path: "/tmp/one", Type: "addressbook"}
	entry := contact.Contact{Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}}}, Book: book}
	m := &model{mode: modeList, books: []config.Source{book}, contacts: []contact.Contact{entry}, visible: []contact.Contact{entry}, selected: map[string]bool{}}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.focusedPane != paneDetails || m.mode != modeList {
		t.Fatalf("Enter from Contacts: pane=%v mode=%v", m.focusedPane, m.mode)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if m.mode != modeForm || m.formOrigin != paneDetails {
		t.Fatalf("e from Details: mode=%v origin=%v", m.mode, m.formOrigin)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeList || m.focusedPane != paneDetails {
		t.Fatalf("cancelled form: mode=%v pane=%v", m.mode, m.focusedPane)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	if m.focusedPane != paneContacts {
		t.Fatalf("h from Details focused pane %v", m.focusedPane)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.focusedPane != paneDetails {
		t.Fatalf("Tab focused pane %v", m.focusedPane)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if m.mode != modeForm || m.form.editing != nil || m.formOrigin != paneDetails {
		t.Fatalf("n from Details: mode=%v editing=%#v origin=%v", m.mode, m.form.editing, m.formOrigin)
	}
}
func TestMouseWheelScrollsPaneUnderPointer(t *testing.T) {
	entry := contact.Contact{Card: vcard.Card{
		vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}},
		vcard.FieldNote:          []*vcard.Field{{Value: strings.Repeat("long note ", 100)}},
	}}
	m := &model{
		mode:     modeList,
		width:    100,
		height:   20,
		contacts: []contact.Contact{entry},
		visible:  []contact.Contact{entry},
		selected: map[string]bool{},
		mouse:    &mouseState{},
	}
	_ = m.View()

	_, _ = m.updateMouse(tea.MouseEvent{X: 80, Y: 10, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if m.focusedPane != paneDetails || m.detailScroll != 1 {
		t.Fatalf("wheel over Details: pane=%v scroll=%d", m.focusedPane, m.detailScroll)
	}
}

func TestContactActionButtonsFollowSelectionAndDestinations(t *testing.T) {
	one := config.Source{Path: "/one", Type: "addressbook", DisplayName: "One"}
	two := config.Source{Path: "/two", Type: "addressbook", DisplayName: "Two"}
	contacts := []contact.Contact{
		{Path: "/one/a.vcf", Book: one, Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}}}},
		{Path: "/one/b.vcf", Book: one, Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Bob"}}}},
	}
	m := &model{mode: modeList, width: 100, height: 30, books: []config.Source{one, two}, contacts: contacts, visible: contacts, selected: map[string]bool{contacts[0].Path: true}, mouse: &mouseState{}}
	_ = m.View()
	if !hasMouseTarget(m, mouseMoveAction) || !hasMouseTarget(m, mouseCopyAction) || hasMouseTarget(m, mouseMergeAction) {
		t.Fatalf("one-selection actions = %#v", m.mouse.hits)
	}

	m.selected[contacts[1].Path] = true
	_ = m.View()
	if !hasMouseTarget(m, mouseMergeAction) {
		t.Fatal("Merge button is hidden for two selected contacts")
	}
}

func TestReadonlyContactFooterAndHelp(t *testing.T) {
	readonly := config.Source{Path: "/readonly", Type: "addressbook", DisplayName: "Archive", Readonly: true}
	writable := config.Source{Path: "/writable", Type: "addressbook", DisplayName: "Personal"}
	contacts := []contact.Contact{
		{Path: "/readonly/a.vcf", Book: readonly},
		{Path: "/writable/b.vcf", Book: writable},
	}
	m := &model{mode: modeList, books: []config.Source{readonly, writable}, contacts: contacts, visible: contacts,
		selected: map[string]bool{contacts[0].Path: true, contacts[1].Path: true}}
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		m.focusedPane = pane
		legend := m.shortcutsLegend()
		if strings.Contains(legend, "Edit") || strings.Contains(legend, "Delete") || !strings.Contains(legend, "[n] New") {
			t.Fatalf("readonly pane %v footer: %q", pane, legend)
		}
		help := strings.Join(m.helpLines(), "\n")
		if !strings.Contains(help, "Edit contact (writable items only)") {
			t.Fatalf("readonly pane %v help lost Edit: %q", pane, help)
		}
		if pane == paneContacts {
			if !strings.Contains(help, "Delete selected contacts (writable items only)") ||
				!strings.Contains(help, "Move selected contacts (writable items only)") ||
				!strings.Contains(help, "Merge selected contacts (writable items only)") ||
				!strings.Contains(legend, "[c] Copy") ||
				strings.Contains(legend, "[m] Move") || strings.Contains(legend, "[M] Merge") {
				t.Fatalf("readonly selection actions: help=%q footer=%q", help, legend)
			}
		}
	}
	m.cursor = 1
	m.focusedPane = paneContacts
	if legend := m.shortcutsLegend(); !strings.Contains(legend, "[e] Edit") || strings.Contains(legend, "[d] Delete") {
		t.Fatalf("writable current contact with mixed selection footer: %q", legend)
	}
	delete(m.selected, contacts[0].Path)
	m.focusedPane = paneContacts
	if legend := m.shortcutsLegend(); !strings.Contains(legend, "[e] Edit") || !strings.Contains(legend, "[d] Delete") {
		t.Fatalf("writable selection footer: %q", legend)
	}
	m.focusedPane = paneDetails
	if legend := m.shortcutsLegend(); !strings.Contains(legend, "[enter/e] Edit") {
		t.Fatalf("writable details footer: %q", legend)
	}
}

func TestKeyboardContactActionHelp(t *testing.T) {
	m := keyboardContactModel(make(vcard.Card), "")
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		m.focusedPane = pane
		help := strings.Join(m.helpLines(), "\n")
		footer := m.shortcutsLegend()
		for _, want := range []string{"Open contact email or web page", "Copy selected contact value"} {
			if !strings.Contains(help, want) {
				t.Fatalf("pane %d help missing %q: %s", pane, want, help)
			}
		}
		if !strings.Contains(footer, "[o] Open") || !strings.Contains(footer, "[y] Copy") {
			t.Fatalf("pane %d footer missing contact actions: %s", pane, footer)
		}
	}
}
func TestNewRequiresWritableAddressbook(t *testing.T) {
	locked := config.Source{Path: "/archive", Type: "addressbook", Readonly: true}
	entry := contact.Contact{Path: "/archive/ada.vcf", Book: locked}
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		m := &model{mode: modeList, focusedPane: pane, books: []config.Source{locked},
			contacts: []contact.Contact{entry}, visible: []contact.Contact{entry}}
		if strings.Contains(m.shortcutsLegend(), "[n] New") ||
			!strings.Contains(strings.Join(m.helpLines(), "\n"), "writable addressbook required") {
			t.Fatalf("pane %d advertises unavailable New", pane)
		}
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
		if m.mode != modeList || m.message != "no writable addressbooks configured" || !m.messageErr {
			t.Fatalf("pane %d opened unavailable New: mode=%v message=%q", pane, m.mode, m.message)
		}
	}
}

func TestMouseMailFailureShowsReason(t *testing.T) {
	card := make(vcard.Card)
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	entry := contact.Contact{Card: card, Path: "/contacts/ada.vcf"}
	m := &model{mode: modeList, visible: []contact.Contact{entry}, contacts: []contact.Contact{entry},
		styles: DefaultStyles(), mouse: &mouseState{}, width: 110, height: 40}
	_ = m.View()
	for _, hit := range m.mouse.hits {
		if hit.kind != mouseDetailMail {
			continue
		}
		_, cmd := m.Update(tea.MouseMsg(tea.MouseEvent{
			X: hit.rect.x, Y: hit.rect.y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
		}))
		if cmd == nil {
			t.Fatal("Mail click did not start the launcher")
		}
		_, _ = m.Update(detailActionResultMsg{id: m.detailActionStatusID, err: errors.New("no mailto handler")})
		if view := ansi.Strip(m.View()); !strings.Contains(view, "Mail failed: no mailto handler") {
			t.Fatalf("Mail click hid the launcher error:\n%s", view)
		}
		return
	}
	t.Fatal("no Mail button in contact Details")
}

func TestDetailActionFeedback(t *testing.T) {
	card := vcard.Card{
		vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}},
		vcard.FieldURL:           []*vcard.Field{{Value: "https://example.test"}},
	}
	entry := contact.Contact{Path: "/contacts/ada.vcf", Card: card}
	m := &model{
		visible:              []contact.Contact{entry},
		contacts:             []contact.Contact{entry},
		styles:               DefaultStyles(),
		mouse:                &mouseState{},
		detailActionStatusID: 7,
		detailStatus: detailActionStatus{
			action: detailActionCopy,
			key:    detailPathKey,
			value:  entry.Path,
		},
	}

	updated, cmd := m.Update(detailActionResultMsg{id: 7})
	m = updated.(*model)
	if cmd == nil || !strings.Contains(m.contactDetailsView(60, 30, 0, 0), " Copied") {
		t.Fatal("successful copy did not show Copied or schedule expiry")
	}
	updated, _ = m.Update(detailActionExpiredMsg{id: 7})
	m = updated.(*model)
	if strings.Contains(m.contactDetailsView(60, 30, 0, 0), " Copied") {
		t.Fatal("Copied label did not expire")
	}

	m.detailActionStatusID = 8
	m.detailStatus = detailActionStatus{action: detailActionOpen, key: vcard.FieldURL, value: "https://example.test"}
	updated, _ = m.Update(detailActionResultMsg{id: 8, err: errors.New("no handler")})
	m = updated.(*model)
	if !strings.Contains(m.contactDetailsView(60, 30, 0, 0), "󰖟 Open Failed") {
		t.Fatal("failed open did not persist on its button")
	}
}

func TestEditDeleteCancelPreservesUnsavedContact(t *testing.T) {
	entry := contact.Contact{Path: "/contacts/ada.vcf", Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Persisted"}}}}
	m := &model{mode: modeList, contacts: []contact.Contact{entry}, visible: []contact.Contact{entry}, selected: map[string]bool{}}
	m.startForm(&m.visible[0], nil)
	m.form.card.SetValue(vcard.FieldFormattedName, "Unsaved")
	for i, row := range m.editorRows() {
		if row.key == "form-delete" {
			m.form.cursor = i
			break
		}
	}
	_, _ = m.updateForm(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeConfirm || m.dialogFocus != dialogFocusCancel {
		t.Fatalf("Delete action: mode=%v focus=%v", m.mode, m.dialogFocus)
	}
	_, _ = m.updateConfirm(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeForm || m.form.card.Value(vcard.FieldFormattedName) != "Unsaved" {
		t.Fatalf("cancelled deletion lost form: mode=%v card=%#v", m.mode, m.form.card)
	}
}
func TestSaveSelectsSavedContact(t *testing.T) {
	book := config.Source{Path: t.TempDir(), Type: "addressbook", DisplayName: "Personal"}
	cfg := &config.Config{Sources: []config.Source{book}}
	m := &model{
		store:    contact.NewStore(cfg),
		cfg:      cfg,
		books:    []config.Source{book},
		mode:     modeList,
		selected: map[string]bool{},
	}
	m.startForm(nil, nil)
	m.form.card.SetValue(vcard.FieldFormattedName, "Ada")

	if cmd := m.saveForm(); cmd != nil {
		t.Fatal("normal save returned a command")
	}
	if m.mode != modeList || m.current() == nil || m.current().Name() != "Ada" {
		t.Fatalf("saved contact is not selected: mode=%v current=%#v", m.mode, m.current())
	}
}

func TestFailedAddEmailSaveStaysInForm(t *testing.T) {
	temp := t.TempDir()
	file := filepath.Join(temp, "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	book := config.Source{Path: file, Type: "addressbook", DisplayName: "Broken"}
	cfg := &config.Config{Sources: []config.Source{book}}
	m := &model{store: contact.NewStore(cfg), cfg: cfg, books: []config.Source{book}, quitAfterSave: true, mode: modeList}
	m.startForm(nil, nil)
	m.form.card.SetValue(vcard.FieldFormattedName, "Ada")

	if cmd := m.saveForm(); cmd != nil || m.mode != modeForm || m.form.errMsg == "" {
		t.Fatalf("failed add-email save: command=%v mode=%v error=%q", cmd, m.mode, m.form.errMsg)
	}
}

func TestWorkspaceKeepsContactsVisibleBesideEditor(t *testing.T) {
	entry := contact.Contact{Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}}}}
	m := &model{mode: modeList, width: 100, height: 30, contacts: []contact.Contact{entry}, visible: []contact.Contact{entry}, selected: map[string]bool{}, mouse: &mouseState{}}
	m.startForm(&m.visible[0], nil)
	for i, row := range m.editorRows() {
		if row.key == "form-delete" {
			m.form.cursor = i
			break
		}
	}

	view := ansi.Strip(m.View())
	for _, want := range []string{"Contacts", "Ada", "Edit contact", "Save", "Cancel", "Delete"} {
		if !strings.Contains(view, want) {
			t.Fatalf("workspace editor does not contain %q:\n%s", want, view)
		}
	}
}

func hasMouseTarget(m *model, target mouseTarget) bool {
	for _, hit := range m.mouse.hits {
		if hit.kind == target {
			return true
		}
	}
	return false
}

func TestReadonlyContactAllowsCopyButNotMutation(t *testing.T) {
	root := t.TempDir()
	readonly := config.Source{Path: filepath.Join(root, "source"), Types: []string{"contacts"}, Readonly: true}
	target := config.Source{Path: filepath.Join(root, "target"), Types: []string{"contacts"}}
	path := filepath.Join(readonly.Path, "ada.vcf")
	if err := os.MkdirAll(readonly.Path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("BEGIN:VCARD\nVERSION:4.0\nFN:Ada\nEND:VCARD\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Sources: []config.Source{readonly, target}}
	store := contact.NewStore(cfg)
	contacts, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, cfg: cfg, books: cfg.Addressbooks(), contacts: contacts, visible: contacts, selected: map[string]bool{path: true}}
	if !m.canCopy() || m.canMove() || m.canMerge() {
		t.Fatalf("read-only operations: copy=%v move=%v merge=%v", m.canCopy(), m.canMove(), m.canMerge())
	}
	m.startForm(&contacts[0], nil)
	if m.mode == modeForm {
		t.Fatal("opened read-only contact editor")
	}
	m.op, m.bookCursor = opCopy, 1
	if err := m.executeOperation(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("copy removed read-only original: %v", err)
	}
	entries, err := os.ReadDir(target.Path)
	if err != nil || len(entries) != 1 {
		t.Fatalf("copy destination = %#v, %v", entries, err)
	}
}

func TestBookDestinationDialogShowsOnlyWritableNames(t *testing.T) {
	root := t.TempDir()
	books := []config.Source{
		{Path: filepath.Join(root, "one", "contacts"), Types: []string{"contacts"}, DisplayName: "Family"},
		{Path: filepath.Join(root, "archive", "contacts"), Types: []string{"contacts"}, DisplayName: "Archive", Readonly: true},
		{Path: filepath.Join(root, "two", "contacts"), Types: []string{"contacts"}, DisplayName: "Family"},
		{Path: filepath.Join(root, "events"), Types: []string{"events"}, DisplayName: "Events"},
	}
	for _, op := range []operation{opCopy, opMove, opMerge} {
		m := &model{
			mode: modeBooks, op: op, width: 100, height: 30, books: books,
			bookCursor: 0, styles: DefaultStyles(), mouse: &mouseState{},
		}
		view := ansi.Strip(m.bookView())
		for _, want := range []string{"Family (one/contacts)", "Family (two/contacts)"} {
			if !strings.Contains(view, want) {
				t.Fatalf("%v dialog missing %q:\n%s", op, want, view)
			}
		}
		for _, unwanted := range []string{"Archive", "Events", books[0].Path, books[2].Path} {
			if strings.Contains(view, unwanted) {
				t.Fatalf("%v dialog shows %q:\n%s", op, unwanted, view)
			}
		}
		var targets []mouseHit
		for _, hit := range m.mouse.hits {
			if hit.kind == mouseBook {
				targets = append(targets, hit)
			}
		}
		if len(targets) != 2 || targets[0].index != 0 || targets[1].index != 2 ||
			targets[1].rect.y != targets[0].rect.y+1 {
			t.Fatalf("%v destination mouse targets = %+v", op, targets)
		}
	}
	books[0].Path = filepath.Join(root, "a", "personal", "contacts")
	books[2].Path = filepath.Join(root, "b", "personal", "contacts")
	m := &model{mode: modeBooks, op: opCopy, width: 100, height: 30, books: books, styles: DefaultStyles(), mouse: &mouseState{}}
	view := ansi.Strip(m.bookView())
	for _, want := range []string{"Family (a/personal/contacts)", "Family (b/personal/contacts)"} {
		if !strings.Contains(view, want) {
			t.Fatalf("shared folder names were not distinguished by a short suffix:\n%s", view)
		}
	}
	for _, book := range []config.Source{books[0], books[2]} {
		if strings.Contains(view, book.Path) {
			t.Fatalf("full path leaked into destination dialog:\n%s", view)
		}
	}
	books[2].DisplayName = "Work"
	m = &model{mode: modeBooks, op: opCopy, width: 100, height: 30, books: books, styles: DefaultStyles(), mouse: &mouseState{}}
	view = ansi.Strip(m.bookView())
	if !strings.Contains(view, "Family") || !strings.Contains(view, "Work") || strings.Contains(view, "personal/contacts") {
		t.Fatalf("unique names should have no path fragments:\n%s", view)
	}
}
