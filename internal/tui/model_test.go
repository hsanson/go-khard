package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/emersion/go-vcard"
	"github.com/hsanson/go-khard/internal/config"
	"github.com/hsanson/go-khard/internal/contact"
)

func TestEscapeQuitsContactList(t *testing.T) {
	m := &model{mode: modeList}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("escape did not return a quit command")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Fatalf("escape command returned %T, want tea.QuitMsg", msg)
	}
}
func TestQQuitsDetailsPane(t *testing.T) {
	m := &model{mode: modeList, focusedPane: paneDetails}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q in Details did not return a quit command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q in Details did not quit")
	}
}

func keyboardContactModel(card vcard.Card, path string) *model {
	entry := contact.Contact{Card: card, Path: path, Book: config.Source{Readonly: true}}
	return &model{
		mode: modeList, contacts: []contact.Contact{entry}, visible: []contact.Contact{entry},
		styles: DefaultStyles(), mouse: &mouseState{}, width: 110, height: 40,
	}
}

func TestKeyboardOpenPickerInBothPanes(t *testing.T) {
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada")
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	card.AddValue(vcard.FieldEmail, " ")
	card.AddValue(vcard.FieldURL, "https://example.test")
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		m := keyboardContactModel(card, "/private/ada.vcf")
		m.focusedPane = pane
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
		if cmd != nil || m.mode != modeDetailChoices || len(m.detailChoices) != 3 ||
			m.detailChoices[0].index != 0 || m.detailChoices[0].action != detailActionMail ||
			m.detailChoices[1].index != 1 || m.detailChoices[1].action != detailActionMail ||
			m.detailChoices[2].key != vcard.FieldURL || m.detailChoices[2].action != detailActionOpen {
			t.Fatalf("pane %d open choices = %#v, mode %d", pane, m.detailChoices, m.mode)
		}
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "Open link") || !strings.Contains(view, "ada@example.test") ||
			!strings.Contains(view, "https://example.test") || strings.Contains(view, "/private/ada.vcf") {
			t.Fatalf("pane %d open picker shows wrong values:\n%s", pane, view)
		}
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
		if m.detailChoiceCursor != 1 {
			t.Fatalf("pane %d j moved to %d, want 1", pane, m.detailChoiceCursor)
		}
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'k'}})
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
		if m.detailChoiceCursor != 2 {
			t.Fatalf("pane %d k/up did not wrap: %d", pane, m.detailChoiceCursor)
		}
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
		if m.focusedPane != pane || m.mode != modeDetailChoices {
			t.Fatalf("pane %d picker let Tab change focus", pane)
		}
		_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd == nil || m.mode != modeList || m.focusedPane != pane ||
			m.detailStatus.action != detailActionMail || m.detailStatus.key != vcard.FieldEmail ||
			m.detailStatus.index != 1 || m.detailStatus.value != "ada@example.test" {
			t.Fatalf("pane %d mail selection = %#v, mode %d", pane, m.detailStatus, m.mode)
		}
		for _, cancel := range []tea.KeyMsg{
			{Type: tea.KeyEsc},
			{Type: tea.KeyRunes, Runes: []rune{'q'}},
		} {
			_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
			_, cmd = m.Update(cancel)
			if cmd != nil || m.mode != modeList || m.focusedPane != pane {
				t.Fatalf("pane %d cancel %s left picker active", pane, cancel.String())
			}
		}
	}
}

func TestKeyboardOpenEmailAndWebpagePicker(t *testing.T) {
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada")
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	card.AddValue(vcard.FieldURL, "https://example.test")
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		m := keyboardContactModel(card, "/private/ada.vcf")
		m.focusedPane = pane
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
		if cmd != nil || m.mode != modeDetailChoices || len(m.detailChoices) != 2 {
			t.Fatalf("pane %d did not offer both links: %#v", pane, m.detailChoices)
		}
		view := ansi.Strip(m.View())
		if !strings.Contains(view, "ada@example.test") || !strings.Contains(view, "https://example.test") ||
			strings.Contains(view, "/private/ada.vcf") {
			t.Fatalf("pane %d link picker content:\n%s", pane, view)
		}
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
		_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd == nil || m.mode != modeList || m.detailStatus.action != detailActionOpen ||
			m.detailStatus.key != vcard.FieldURL || m.detailStatus.value != "https://example.test" {
			t.Fatalf("pane %d webpage selection = %#v, mode %d", pane, m.detailStatus, m.mode)
		}
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
		_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd == nil || m.detailStatus.action != detailActionMail ||
			m.detailStatus.key != vcard.FieldEmail || m.detailStatus.value != "ada@example.test" {
			t.Fatalf("pane %d email selection = %#v", pane, m.detailStatus)
		}
	}
}

func TestKeyboardCopyPickerAndButtonFeedback(t *testing.T) {
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada")
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	card.AddValue(vcard.FieldURL, "https://example.test")
	card.AddValue(vcard.FieldTelephone, "+1-555-0100")
	card.AddValue(vcard.FieldAddress, ";;1 Main Street;London;;;UK")
	m := keyboardContactModel(card, "/private/ada.vcf")
	m.focusedPane = paneDetails
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd != nil || m.mode != modeDetailChoices || len(m.detailChoices) != 4 ||
		m.detailChoices[0].key != vcard.FieldEmail || m.detailChoices[1].index != 1 ||
		m.detailChoices[2].key != vcard.FieldURL || m.detailChoices[3].key != detailPathKey {
		t.Fatalf("copy choices = %#v", m.detailChoices)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Copy value") || !strings.Contains(view, "vCard file path") ||
		strings.Contains(view, "/private/ada.vcf") || strings.Contains(view, "+1-555-0100") ||
		strings.Contains(view, "1 Main Street") {
		t.Fatalf("copy picker exposes path or offers unsupported fields:\n%s", view)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.mode != modeList || m.detailStatus.action != detailActionCopy ||
		m.detailStatus.key != vcard.FieldEmail || m.detailStatus.index != 1 {
		t.Fatalf("duplicate email selection = %#v, mode %d", m.detailStatus, m.mode)
	}
	_, tick := m.Update(detailActionResultMsg{id: m.detailActionStatusID})
	label, _ := m.detailActionButton(detailActionCopy, vcard.FieldEmail, 1, "ada@example.test", " Copy")
	other, _ := m.detailActionButton(detailActionCopy, vcard.FieldEmail, 0, "ada@example.test", " Copy")
	if tick == nil || label != " Copied" || other != " Copy" || m.message != "" {
		t.Fatalf("copy feedback on wrong button: selected=%q other=%q message=%q", label, other, m.message)
	}
	_, _ = m.Update(detailActionExpiredMsg{id: m.detailActionStatusID})
	label, _ = m.detailActionButton(detailActionCopy, vcard.FieldEmail, 1, "ada@example.test", " Copy")
	if label != " Copy" {
		t.Fatalf("copy feedback did not expire: %q", label)
	}

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	for range 2 {
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.detailStatus.key != vcard.FieldURL || m.detailStatus.value != "https://example.test" {
		t.Fatalf("URL choice did not copy web address: %#v", m.detailStatus)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	for range 3 {
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || m.detailStatus.key != detailPathKey || m.detailStatus.value != "/private/ada.vcf" {
		t.Fatalf("path choice did not copy file path: %#v", m.detailStatus)
	}
}

func TestKeyboardDirectAndMissingContactActions(t *testing.T) {
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		for _, test := range []struct {
			name       string
			card       vcard.Card
			path       string
			open       bool
			copy       bool
			openAction detailAction
		}{
			{name: "no values", card: vcard.Card{vcard.FieldTelephone: []*vcard.Field{{Value: "+1-555-0100"}}}},
			{name: "single email", card: vcard.Card{vcard.FieldEmail: []*vcard.Field{{Value: "ada@example.test"}}},
				open: true, copy: true, openAction: detailActionMail},
			{name: "single web page", card: vcard.Card{vcard.FieldURL: []*vcard.Field{{Value: "https://example.test"}}},
				open: true, copy: true, openAction: detailActionOpen},
			{name: "path only", card: make(vcard.Card), path: "/private/ada.vcf", copy: true},
		} {
			t.Run(fmt.Sprintf("%d/%s", pane, test.name), func(t *testing.T) {
				for _, action := range []struct {
					key  rune
					want bool
				}{{'o', test.open}, {'y', test.copy}} {
					m := keyboardContactModel(test.card, test.path)
					m.focusedPane = pane
					_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{action.key}})
					if (cmd != nil) != action.want || m.mode != modeList || m.focusedPane != pane ||
						m.message != "" || m.messageErr ||
						action.key == 'o' && action.want && m.detailStatus.action != test.openAction {
						t.Fatalf("%c on %s in pane %d: command %v, mode %d, message %q",
							action.key, test.name, pane, cmd != nil, m.mode, m.message)
					}
				}
			})
		}
		m := &model{mode: modeList, focusedPane: pane}
		for _, key := range []rune{'o', 'y'} {
			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
			if cmd != nil || m.mode != modeList || m.message != "" {
				t.Fatalf("%c without contact in pane %d started an action", key, pane)
			}
		}
	}
}

func TestKeyboardActionsUseFocusedContactNotBatchSelection(t *testing.T) {
	first := make(vcard.Card)
	first.AddValue(vcard.FieldEmail, "first@example.test")
	second := make(vcard.Card)
	second.AddValue(vcard.FieldEmail, "second@example.test")
	contacts := []contact.Contact{
		{Path: "/contacts/first.vcf", Card: first},
		{Path: "/contacts/second.vcf", Card: second},
	}
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		for _, action := range []struct {
			key  rune
			want detailAction
		}{{'o', detailActionMail}, {'y', detailActionCopy}} {
			m := &model{mode: modeList, focusedPane: pane, contacts: contacts, visible: contacts,
				cursor: 1, selected: map[string]bool{contacts[0].Path: true}}
			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{action.key}})
			if action.key == 'y' {
				if m.mode != modeDetailChoices || len(m.detailChoices) != 2 ||
					m.detailChoices[0].value != "second@example.test" {
					t.Fatalf("%c in pane %d chose the batch-selected contact: %#v", action.key, pane, m.detailChoices)
				}
			} else if cmd == nil || m.detailStatus.action != action.want ||
				m.detailStatus.value != "second@example.test" {
				t.Fatalf("%c in pane %d chose the wrong contact: %#v", action.key, pane, m.detailStatus)
			}
		}
	}
}

func TestMailFailureShowsReasonInBothPanes(t *testing.T) {
	card := make(vcard.Card)
	card.AddValue(vcard.FieldEmail, "ada@example.test")
	card.AddValue(vcard.FieldURL, "https://example.test")
	for _, pane := range []workspacePane{paneContacts, paneDetails} {
		m := keyboardContactModel(card, "/contacts/ada.vcf")
		m.focusedPane = pane
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
		if cmd != nil || m.mode != modeDetailChoices {
			t.Fatalf("pane %d did not offer email and web page", pane)
		}
		_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if cmd == nil || m.detailStatus.action != detailActionMail {
			t.Fatalf("pane %d did not attempt to mail the selected address", pane)
		}
		_, _ = m.Update(detailActionResultMsg{id: m.detailActionStatusID, err: errors.New("no mailto handler")})
		if view := ansi.Strip(m.View()); !strings.Contains(view, "Mail failed: no mailto handler") {
			t.Fatalf("pane %d hid mail launcher failure:\n%s", pane, view)
		}
		if m.detailStatus.action != detailActionMail || !m.detailStatus.failed {
			t.Fatalf("pane %d lost failed Mail button: %#v", pane, m.detailStatus)
		}
		m.clearDetailAction()
		if view := ansi.Strip(m.View()); strings.Contains(view, "no mailto handler") {
			t.Fatalf("pane %d kept a stale mail error:\n%s", pane, view)
		}
	}
}

func TestKeyboardChoicePickerScrolls(t *testing.T) {
	card := make(vcard.Card)
	for i := range 12 {
		card.AddValue(vcard.FieldEmail, fmt.Sprintf("address%d@example.test", i))
	}
	m := keyboardContactModel(card, "")
	m.height = 20
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	for range 11 {
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	}
	view := ansi.Strip(m.View())
	if m.detailChoiceCursor != 11 || !strings.Contains(view, "address11@example.test") ||
		strings.Contains(view, "address0@example.test") {
		t.Fatalf("long mail list did not scroll to focused address:\n%s", view)
	}
}

func TestBracketsCycleAddressbooksAndPreserveSearch(t *testing.T) {
	one := config.Source{Path: "/tmp/one", Type: "addressbook", DisplayName: "One"}
	two := config.Source{Path: "/tmp/two", Type: "addressbook", DisplayName: "Two"}
	contacts := []contact.Contact{
		{Path: "/tmp/one/a.vcf", Book: one, Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}}}},
		{Path: "/tmp/two/b.vcf", Book: two, Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Bob"}}}},
	}
	search := textinput.New()
	search.SetValue("ada")
	m := &model{
		mode: modeList, books: []config.Source{one, two}, contacts: contacts,
		selected: map[string]bool{contacts[1].Path: true}, search: search,
	}
	m.filter()

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	if m.filterBook != one.Path || len(m.visible) != 1 || m.visible[0].Path != contacts[0].Path {
		t.Fatalf("next addressbook: filter=%q visible=%#v", m.filterBook, m.visible)
	}
	if m.selectedCount() != 0 || m.search.Value() != "ada" {
		t.Fatalf("addressbook cycle selection=%d query=%q", m.selectedCount(), m.search.Value())
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	if m.filterBook != "" || len(m.visible) != 1 {
		t.Fatalf("previous addressbook: filter=%q visible=%#v", m.filterBook, m.visible)
	}
}

func TestSearchFiltersAndNavigatesLive(t *testing.T) {
	search := textinput.New()
	contacts := []contact.Contact{
		{Path: "ada", Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada Lovelace"}}}},
		{Path: "alan", Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Alan Turing"}}}},
	}
	m := &model{mode: modeList, contacts: contacts, visible: contacts, selected: map[string]bool{}, search: search}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if m.mode != modeSearch || len(m.visible) != 2 {
		t.Fatalf("live search: mode=%v visible=%d", m.mode, len(m.visible))
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	if m.cursor != 1 {
		t.Fatalf("Ctrl-J cursor = %d", m.cursor)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeList || m.search.Value() != "a" || len(m.visible) != 2 {
		t.Fatalf("kept search: mode=%v query=%q visible=%d", m.mode, m.search.Value(), len(m.visible))
	}
}

func TestClipUsesTerminalDisplayWidth(t *testing.T) {
	if got := ansi.StringWidth(clip("非常に長い日本語の連絡先名", 12)); got > 12 {
		t.Fatalf("clipped Japanese name width = %d, want <= 12", got)
	}
}

func TestMoveAndDeleteRequireSelections(t *testing.T) {
	one := config.Source{Path: "/tmp/one", Type: "addressbook", DisplayName: "One"}
	two := config.Source{Path: "/tmp/two", Type: "addressbook", DisplayName: "Two"}
	entry := contact.Contact{Path: "/tmp/one/a.vcf", Book: one, Card: make(vcard.Card)}
	m := &model{mode: modeList, books: []config.Source{one, two}, contacts: []contact.Contact{entry}, visible: []contact.Contact{entry}, selected: map[string]bool{}}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if m.mode != modeList || m.op != opNone {
		t.Fatalf("unselected action: mode=%v op=%v", m.mode, m.op)
	}
	m.selected[entry.Path] = true
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	if m.mode != modeBooks || m.op != opMove {
		t.Fatalf("m action: mode=%v op=%v", m.mode, m.op)
	}
	m.cancelBookOperation()
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if m.mode != modeConfirm || m.op != opDelete {
		t.Fatalf("d action: mode=%v op=%v", m.mode, m.op)
	}
}

func TestReadonlyContactActionsShowErrorAndClearOnNextAction(t *testing.T) {
	readonly := config.Source{Path: "/archive", Type: "addressbook", DisplayName: "Archive", Readonly: true}
	writable := config.Source{Path: "/personal", Type: "addressbook", DisplayName: "Personal"}
	contacts := []contact.Contact{
		{Path: "/archive/ada.vcf", Book: readonly},
		{Path: "/personal/bob.vcf", Book: writable},
	}
	m := &model{mode: modeList, books: []config.Source{readonly, writable}, contacts: contacts, visible: contacts,
		selected: map[string]bool{contacts[0].Path: true, contacts[1].Path: true}, styles: DefaultStyles()}
	edit := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}}
	_, _ = m.Update(edit)
	if m.mode != modeList || m.message != "addressbook Archive is read-only" || !m.messageErr ||
		!strings.Contains(m.contactListView(60, 12, 0, 0), m.styles.Error.Render(m.message)) {
		t.Fatalf("readonly list edit: mode=%v message=%q error=%v", m.mode, m.message, m.messageErr)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_, _ = m.Update(edit)
	if m.focusedPane != paneDetails || m.mode != modeList || !m.messageErr {
		t.Fatalf("readonly Details e: pane=%v mode=%v error=%v", m.focusedPane, m.mode, m.messageErr)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	if m.message != "" || m.messageErr {
		t.Fatalf("next action did not clear error: %q", m.message)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeList || m.message != "addressbook Archive is read-only" {
		t.Fatalf("readonly Details Enter: mode=%v message=%q", m.mode, m.message)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if m.mode != modeList || m.op != opNone || m.message != "addressbook Archive is read-only" || !m.messageErr {
		t.Fatalf("mixed selection delete: mode=%v op=%v message=%q", m.mode, m.op, m.message)
	}
	for _, key := range []rune{'m', 'M'} {
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{key}})
		if m.mode != modeList || m.op != opNone || m.message != "addressbook Archive is read-only" || !m.messageErr {
			t.Fatalf("mixed selection %c: mode=%v op=%v message=%q", key, m.mode, m.op, m.message)
		}
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.current().Path != contacts[1].Path || m.message != "" || m.messageErr {
		t.Fatalf("contact change retained error: cursor=%d message=%q", m.cursor, m.message)
	}
	_, _ = m.Update(edit)
	if m.mode != modeForm || m.form.editing == nil || m.form.editing.Path != contacts[1].Path {
		t.Fatalf("writable contact did not open editor: mode=%v", m.mode)
	}
}

func TestReadonlyContactStillAllowsNewAndCopyOut(t *testing.T) {
	readonly := config.Source{Path: "/archive", Type: "addressbook", Readonly: true}
	writable := config.Source{Path: "/personal", Type: "addressbook"}
	entry := contact.Contact{Path: "/archive/ada.vcf", Book: readonly}
	m := &model{mode: modeList, books: []config.Source{readonly, writable}, contacts: []contact.Contact{entry},
		visible: []contact.Contact{entry}, selected: map[string]bool{entry.Path: true}}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	if m.mode != modeBooks || m.op != opCopy || m.books[m.bookCursor].Path != writable.Path {
		t.Fatalf("copy out of readonly source: mode=%v op=%v destination=%d", m.mode, m.op, m.bookCursor)
	}
	m.cancelBookOperation()
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if m.mode != modeForm || m.form.editing != nil || m.books[m.form.book].Readonly {
		t.Fatalf("new from readonly source: mode=%v book=%d", m.mode, m.form.book)
	}
}

func TestMouseSelectsAndFocusesContactDetails(t *testing.T) {
	book := config.Source{Path: "/tmp/one", Type: "addressbook", DisplayName: "One"}
	entry := contact.Contact{Path: "/tmp/one/a.vcf", Book: book, Card: vcard.Card{vcard.FieldFormattedName: []*vcard.Field{{Value: "Ada"}}}}
	m := &model{
		mode: modeList, width: 100, height: 20, books: []config.Source{book},
		contacts: []contact.Contact{entry}, visible: []contact.Contact{entry},
		selected: map[string]bool{}, mouse: &mouseState{},
	}
	_ = m.View()
	var contactHit mouseHit
	for _, hit := range m.mouse.hits {
		if hit.kind == mouseContact {
			contactHit = hit
			break
		}
	}
	_, _ = m.Update(tea.MouseMsg(tea.MouseEvent{
		X: contactHit.rect.x, Y: contactHit.rect.y, Ctrl: true,
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
	}))
	if !m.selected[entry.Path] || m.mode != modeList {
		t.Fatalf("Ctrl-click selected=%v mode=%v", m.selected[entry.Path], m.mode)
	}
	_ = m.View()
	for _, hit := range m.mouse.hits {
		if hit.kind == mouseContact {
			contactHit = hit
			break
		}
	}
	_, _ = m.Update(tea.MouseMsg(tea.MouseEvent{
		X: contactHit.rect.x, Y: contactHit.rect.y,
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
	}))
	if m.mode != modeList || m.focusedPane != paneDetails {
		t.Fatalf("contact click mode=%v pane=%v", m.mode, m.focusedPane)
	}
}

func TestMouseAddressbookLabelCyclesFilter(t *testing.T) {
	one := config.Source{Path: "/tmp/one", Type: "addressbook", DisplayName: "One"}
	two := config.Source{Path: "/tmp/two", Type: "addressbook", DisplayName: "Two"}
	m := &model{
		mode: modeList, width: 100, height: 20, books: []config.Source{one, two},
		selected: map[string]bool{}, mouse: &mouseState{},
	}
	_ = m.View()
	var bookHit mouseHit
	for _, hit := range m.mouse.hits {
		if hit.kind == mouseAddressbook {
			bookHit = hit
			break
		}
	}
	_, _ = m.Update(tea.MouseMsg(tea.MouseEvent{
		X: bookHit.rect.x, Y: bookHit.rect.y,
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft,
	}))
	if m.filterBook != one.Path {
		t.Fatalf("addressbook click filter = %q", m.filterBook)
	}
}

func TestNewContactUsesNAndPlainAIsUnbound(t *testing.T) {
	m := &model{mode: modeList, books: []config.Source{{Path: "/tmp/one", Type: "addressbook"}}}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if m.mode != modeList {
		t.Fatalf("plain a opened new contact form: mode=%v", m.mode)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if m.mode != modeForm || m.form.editing != nil {
		t.Fatalf("n did not open new contact form: mode=%v editing=%#v", m.mode, m.form.editing)
	}
}

func TestAddEmailMatchSelectionStartsMerge(t *testing.T) {
	book := config.Source{Path: "/tmp/one", Type: "addressbook", DisplayName: "One"}
	existingCard := make(vcard.Card)
	existingCard.SetValue(vcard.FieldFormattedName, "Ada Lovelace")
	senderCard := make(vcard.Card)
	senderCard.SetValue(vcard.FieldFormattedName, "Ada Byron")
	senderCard.AddValue(vcard.FieldEmail, "ada@example.net")
	existing := contact.Contact{Card: existingCard, Path: "/tmp/one/ada.vcf", Book: book}
	m := &model{
		mode: modeEmailMatches, books: []config.Source{book},
		emailMatches: []contact.Contact{existing},
		emailSender:  contact.Contact{Card: senderCard},
		selected:     map[string]bool{},
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeConflict && m.mode != modeForm {
		t.Fatalf("selecting match did not start merge: mode=%v", m.mode)
	}
	if len(m.mergeTargets) != 2 || m.mergeTargets[0].Path != existing.Path {
		t.Fatalf("merge targets = %#v", m.mergeTargets)
	}
}

func TestAddEmailCreateNewPrefillsSender(t *testing.T) {
	book := config.Source{Path: "/tmp/one", Type: "addressbook", DisplayName: "One"}
	card := make(vcard.Card)
	card.SetValue(vcard.FieldFormattedName, "Ada Lovelace")
	card.AddValue(vcard.FieldEmail, "ada@example.net")
	m := &model{
		mode: modeEmailMatches, books: []config.Source{book},
		emailMatches:     []contact.Contact{{Card: make(vcard.Card)}},
		emailMatchCursor: 1,
		emailSender:      contact.Contact{Card: card},
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeForm || m.form.editing != nil {
		t.Fatalf("Create new mode=%v editing=%#v", m.mode, m.form.editing)
	}
	if m.form.card.Value(vcard.FieldFormattedName) != "Ada Lovelace" ||
		m.form.card.Value(vcard.FieldEmail) != "ada@example.net" {
		t.Fatalf("prefilled card = %#v", m.form.card)
	}
}

func TestPlainEEditsContactFromList(t *testing.T) {
	entry := contact.Contact{Card: make(vcard.Card)}
	m := &model{mode: modeList, contacts: []contact.Contact{entry}, visible: []contact.Contact{entry}, selected: map[string]bool{}}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if m.mode != modeForm || m.form.editing == nil {
		t.Fatalf("e did not open contact editor: mode=%v editing=%#v", m.mode, m.form.editing)
	}
}

func TestQReturnsFromContactEditorToList(t *testing.T) {
	m := &model{mode: modeList}
	m.startForm(nil, nil)
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = updated.(*model)
	if cmd != nil || m.mode != modeList {
		t.Fatalf("q from editor: mode=%v command=%v", m.mode, cmd)
	}
}
