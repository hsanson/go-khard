package tui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/x/ansi"
	"github.com/emersion/go-vcard"
	"github.com/hsanson/go-khard/internal/config"
	"github.com/hsanson/go-khard/internal/contact"
)

func (m *model) current() *contact.Contact {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return nil
	}
	return &m.visible[m.cursor]
}

func (m *model) showReadonlyError(c *contact.Contact) {
	m.message = fmt.Sprintf("addressbook %s is read-only", c.Book.Name())
	m.messageErr = true
	m.readonlyFeedback = true
}

func (m *model) selectedTargets() []contact.Contact {
	out := make([]contact.Contact, 0, m.selectedCount())
	for _, c := range m.contacts {
		if m.selected[c.Path] {
			out = append(out, c)
		}
	}
	return out
}

func (m *model) targets() []contact.Contact {
	if m.op == opMerge && len(m.mergeTargets) > 0 {
		return m.mergeTargets
	}
	if m.op == opDelete && m.deleteTarget != nil {
		return []contact.Contact{*m.deleteTarget}
	}
	return m.selectedTargets()
}

func (m *model) updateEmailMatches(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	total := len(m.emailMatches) + 1
	switch k.String() {
	case "esc", "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		cycleDialogAction(&m.dialogFocus, 1, false)
	case "shift+tab":
		cycleDialogAction(&m.dialogFocus, -1, false)
	case "j", "down":
		moveDialogCursor(&m.dialogFocus, &m.emailMatchCursor, total, 1, false)
	case "k", "up":
		moveDialogCursor(&m.dialogFocus, &m.emailMatchCursor, total, -1, false)
	case "left", "h":
		selectDialogAction(&m.dialogFocus, dialogFocusPrimary)
	case "right", "l":
		selectDialogAction(&m.dialogFocus, dialogFocusCancel)
	case "enter", " ":
		return m.activateEmailMatchDialog()
	}
	return m, nil
}

func (m *model) activateEmailMatchDialog() (tea.Model, tea.Cmd) {
	if m.dialogFocus == dialogFocusCancel {
		return m, tea.Quit
	}
	if m.emailMatchCursor == len(m.emailMatches) {
		m.startForm(&m.emailSender, nil)
		m.form.editing = nil
		return m, nil
	}
	existing := m.emailMatches[m.emailMatchCursor]
	if existing.Book.Readonly {
		m.message = "cannot merge a read-only contact"
		m.messageErr = true
		return m, nil
	}
	m.op = opMerge
	m.mergeTargets = []contact.Contact{existing, m.emailSender}
	for i, book := range m.books {
		if book.Path == existing.Book.Path {
			m.bookCursor = i
			break
		}
	}
	return m, m.prepareMerge(m.books[m.bookCursor])
}
func (m *model) selectedCount() int {
	n := 0
	for _, v := range m.selected {
		if v {
			n++
		}
	}
	return n
}
func (m *model) pageSize() int {
	return m.contactListBodyHeight(m.listPaneHeight())
}
func (m *model) clamp() {
	if len(m.visible) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor = max(0, min(m.cursor, len(m.visible)-1))
	page := m.pageSize()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
}
func (m *model) filter() {
	q := normalizeSearchText(strings.TrimSpace(m.search.Value()))
	m.visible = nil
	for _, c := range m.contacts {
		if m.filterBook != "" && c.Book.Path != m.filterBook {
			continue
		}
		if q == "" || fuzzy(c.SearchText(), q) {
			m.visible = append(m.visible, c)
		}
	}
	m.cursor = 0
	m.offset = 0
	m.resetDetailState()
}

func (m *model) cycleAddressbook(delta int) {
	total := len(m.books) + 1
	if total <= 1 {
		return
	}
	index := 0
	for i, book := range m.books {
		if book.Path == m.filterBook {
			index = i + 1
			break
		}
	}
	index = (index + delta + total) % total
	m.filterBook = ""
	if index > 0 {
		m.filterBook = m.books[index-1].Path
	}
	m.selected = map[string]bool{}
	m.filter()
}

func (m *model) filterBookName() string {
	if m.filterBook == "" {
		return "All"
	}
	for _, book := range m.books {
		if book.Path == m.filterBook {
			return book.Name()
		}
	}
	return "All"
}

func normalizeSearchText(value string) string {
	value = strings.ToLower(value)
	return strings.NewReplacer("_", " ", "/", " ", "-", " ").Replace(value)
}

func fuzzy(text, q string) bool {
	text = normalizeSearchText(text)
	q = normalizeSearchText(q)
	i := 0
	query := []rune(q)
	for _, r := range text {
		if i < len(query) && r == query[i] {
			i++
		}
	}
	return i == len(query)
}
func clip(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= n {
		return s
	}
	return ansi.Truncate(s, n, "…")
}

func (m *model) startBookOperation(op operation) {
	m.op = op
	if len(m.targets()) == 0 {
		m.op = opNone
		m.message = "no contact"
		m.messageErr = true
		return
	}
	choices := m.writableBooks()
	if len(choices) == 0 {
		m.op = opNone
		m.message = "no writable addressbooks configured"
		m.messageErr = true
		return
	}
	m.bookCursor = choices[0]
	m.dialogFocus = dialogFocusControl
	m.mode = modeBooks
}

func (m *model) cancelBookOperation() {
	m.mode = modeList
	m.op = opNone
	m.mergeTargets = nil
	m.dialogFocus = dialogFocusControl
}

func (m *model) activateBookDialog() (tea.Model, tea.Cmd) {
	if m.dialogFocus == dialogFocusCancel {
		m.cancelBookOperation()
		return m, nil
	}
	if len(m.books) == 0 || m.books[m.bookCursor].Readonly {
		return m, nil
	}
	if m.op == opMerge {
		return m, m.prepareMerge(m.books[m.bookCursor])
	}
	m.mode = modeConfirm
	m.dialogFocus = dialogFocusPrimary
	return m, nil
}

func (m *model) startConfirmation(op operation) {
	m.op = op
	m.deleteTarget = nil
	if len(m.targets()) == 0 {
		m.op = opNone
		m.message = "no contact"
		m.messageErr = true
		return
	}
	m.mode = modeConfirm
	m.dialogFocus = dialogFocusPrimary
}

func (m *model) confirmText() string {
	n := len(m.targets())
	switch m.op {
	case opCopy:
		return fmt.Sprintf("Copy %d contact(s) to %s?", n, m.books[m.bookCursor].Name())
	case opMove:
		return fmt.Sprintf("Move %d contact(s) to %s?", n, m.books[m.bookCursor].Name())
	case opDelete:
		return fmt.Sprintf("Permanently delete %d contact(s)?", n)
	case opMerge:
		return fmt.Sprintf("Merge %d contacts into one and delete the source files?", n)
	}
	return "Continue?"
}

func (m *model) activateConfirmation() (tea.Model, tea.Cmd) {
	if m.dialogFocus == dialogFocusCancel {
		m.cancelConfirmation()
		return m, nil
	}
	if m.op == opMerge {
		return m, m.saveForm()
	}
	preferred, fallback := m.currentPath(), m.cursor
	deleteFromForm := m.op == opDelete && m.deleteTarget != nil
	err := m.executeOperation()
	if deleteFromForm && err != nil {
		m.form.errMsg = err.Error()
		m.mode = modeForm
		m.op = opNone
		m.deleteTarget = nil
		return m, nil
	}
	m.mode = modeList
	m.op = opNone
	m.deleteTarget = nil
	if deleteFromForm {
		m.form = formState{}
		m.focusedPane = m.formOrigin
		preferred = ""
	}
	m.reload(err, preferred, fallback)
	return m, nil
}

func (m *model) cancelConfirmation() {
	switch {
	case m.op == opCopy || m.op == opMove:
		m.mode = modeBooks
		m.dialogFocus = dialogFocusControl
	case m.op == opMerge:
		m.mode = modeForm
		m.dialogFocus = dialogFocusControl
	case m.op == opDelete && m.deleteTarget != nil:
		m.mode = modeForm
		m.op = opNone
		m.deleteTarget = nil
		m.dialogFocus = dialogFocusControl
	default:
		m.mode = modeList
		m.op = opNone
	}
}
func (m *model) executeOperation() error {
	targets := m.targets()
	if (m.op == opCopy || m.op == opMove || m.op == opMerge) && m.books[m.bookCursor].Readonly {
		return fmt.Errorf("destination addressbook is read-only")
	}
	if m.op != opCopy {
		for _, c := range targets {
			if c.Book.Readonly {
				return fmt.Errorf("addressbook %s is read-only", c.Book.Name())
			}
		}
	}
	switch m.op {
	case opDelete:
		for _, c := range targets {
			if err := m.store.Delete(c); err != nil {
				return err
			}
		}
	case opCopy:
		book := m.books[m.bookCursor]
		for _, c := range targets {
			card := contact.Clone(c.Card)
			delete(card, vcard.FieldUID)
			if _, err := m.store.Save(card, book, ""); err != nil {
				return err
			}
		}
	case opMove:
		book := m.books[m.bookCursor]
		for _, c := range targets {
			if c.Book.Path == book.Path {
				continue
			}
			if _, err := m.store.Save(contact.Clone(c.Card), book, ""); err != nil {
				return err
			}
			if err := m.store.Delete(c); err != nil {
				return err
			}
		}
	}
	return nil
}
func (m *model) reload(err error, preferredPath string, fallback int) {
	if err != nil {
		m.message = "error: " + err.Error()
		m.messageErr = true
		return
	}
	contacts, loadErr := m.store.Load()
	if loadErr != nil {
		m.message = "error: " + loadErr.Error()
		m.messageErr = true
		return
	}
	m.contacts = contacts
	m.selected = map[string]bool{}
	m.search.SetValue("")
	m.filter()
	if index := selectedContactByPath(m.visible, preferredPath); index >= 0 {
		m.cursor = index
	} else if len(m.visible) > 0 {
		m.cursor = min(fallback, len(m.visible)-1)
	}
	m.clamp()
	m.message = "saved"
	m.messageErr = false
}

func (m *model) startForm(c *contact.Contact, merged []contact.Contact) {
	card := make(vcard.Card)
	if c != nil && c.Path != "" && c.Book.Readonly {
		m.message = "contact is read-only"
		m.messageErr = true
		return
	}
	if c != nil {
		card = contact.Clone(c.Card)
	}
	book := 0
	if c != nil {
		for i, candidate := range m.books {
			if candidate.Path == c.Book.Path {
				book = i
				break
			}
		}
	} else if m.filterBook != "" {
		for i, candidate := range m.books {
			if candidate.Path == m.filterBook {
				book = i
				break
			}
		}
	}
	if len(m.books) > 0 && m.books[book].Readonly {
		for _, index := range m.writableBooks() {
			book = index
			break
		}
	}
	m.formOrigin = m.focusedPane
	m.form = formState{card: card, cursor: 1, book: book, editing: c, merged: merged}
	m.mode = modeForm
}

func (m *model) startNewContact() {
	if len(m.writableBooks()) == 0 {
		m.message = "no writable addressbooks configured"
		m.messageErr = true
		return
	}
	m.startForm(nil, nil)
}

func (m *model) startFormDelete() {
	if m.form.editing == nil {
		return
	}
	target := *m.form.editing
	m.deleteTarget = &target
	m.op = opDelete
	m.mode = modeConfirm
	m.dialogFocus = dialogFocusCancel
}

func (m *model) preparedFormCard() (vcard.Card, bool) {
	if len(m.books) == 0 {
		m.form.errMsg = "No addressbooks configured"
		return nil, false
	}
	if m.books[m.form.book].Readonly {
		m.form.errMsg = "Addressbook is read-only"
		return nil, false
	}
	card := contact.Clone(m.form.card)
	if strings.TrimSpace(card.Value(vcard.FieldFormattedName)) == "" {
		card.SetValue(vcard.FieldFormattedName, formattedNameFromCard(card))
	}
	if strings.TrimSpace(card.Value(vcard.FieldFormattedName)) == "" {
		m.form.errMsg = "Formatted name or a name component is required"
		return nil, false
	}
	m.form.errMsg = ""
	return card, true
}

func (m *model) saveOrConfirmForm() (tea.Model, tea.Cmd) {
	if _, ok := m.preparedFormCard(); !ok {
		return m, nil
	}
	if len(m.form.merged) > 0 {
		m.op = opMerge
		m.mode = modeConfirm
		m.dialogFocus = dialogFocusPrimary
		return m, nil
	}
	return m, m.saveForm()
}

func (m *model) cancelForm() (tea.Model, tea.Cmd) {
	if m.quitAfterSave {
		return m, tea.Quit
	}
	m.mode = modeList
	m.op = opNone
	m.mergeTargets = nil
	m.focusedPane = m.formOrigin
	return m, nil
}

func (m *model) saveForm() tea.Cmd {
	card, ok := m.preparedFormCard()
	if !ok {
		m.mode = modeForm
		return nil
	}
	existing := ""
	if m.form.editing != nil {
		existing = m.form.editing.Path
	}
	if m.form.editing != nil && m.form.editing.Path != "" && m.form.editing.Book.Readonly {
		m.form.errMsg = "Contact is read-only"
		return nil
	}
	book := m.books[m.form.book]
	if m.form.editing != nil && m.form.editing.Book.Path != book.Path {
		existing = ""
	}
	savedPath, err := m.store.Save(card, book, existing)
	if err == nil && m.form.editing != nil && existing == "" {
		err = m.store.Delete(*m.form.editing)
	}
	if err == nil && len(m.form.merged) > 0 {
		for _, c := range m.form.merged {
			if c.Path != "" && c.Path != existing {
				if deleteErr := m.store.Delete(c); deleteErr != nil && !os.IsNotExist(deleteErr) {
					err = deleteErr
					break
				}
			}
		}
	}
	if err != nil {
		m.form.errMsg = err.Error()
		m.mode = modeForm
		m.op = opNone
		return nil
	}
	fallback := m.cursor
	m.mode = modeList
	m.op = opNone
	m.mergeTargets = nil
	m.focusedPane = m.formOrigin
	m.reload(nil, savedPath, fallback)
	if m.quitAfterSave {
		return tea.Quit
	}
	return nil
}

func (m *model) startMerge() tea.Cmd {
	targets := m.selectedTargets()
	if len(targets) < 2 {
		m.message = "select at least two contacts to merge"
		m.messageErr = true
		return nil
	}
	m.mergeTargets = targets
	books := map[string]bool{}
	for _, c := range targets {
		books[c.Book.Path] = true
	}
	m.op = opMerge
	if len(books) > 1 {
		m.mode = modeBooks
		m.bookCursor = m.writableBooks()[0]
		m.dialogFocus = dialogFocusControl
		return nil
	}
	for i, book := range m.books {
		if book.Path == targets[0].Book.Path {
			m.bookCursor = i
			break
		}
	}
	return m.prepareMerge(m.books[m.bookCursor])
}
func (m *model) prepareMerge(book config.Source) tea.Cmd {
	targets := m.targets()
	cards := make([]vcard.Card, len(targets))
	for i, c := range targets {
		cards[i] = c.Card
	}
	conf := contact.Conflicts(cards)
	m.conflicts = nil
	m.conflictValues = conf
	m.conflictChoice = map[string]string{}
	for k, vals := range conf {
		m.conflicts = append(m.conflicts, k)
		m.conflictChoice[k] = vals[0]
	}
	sortStrings(m.conflicts)
	if len(m.conflicts) > 0 {
		m.mode = modeConflict
		m.conflictCursor = 0
		return m.openConflictForm()
	}
	m.finishMerge()
	return nil
}
func (m *model) openConflictForm() tea.Cmd {
	if m.conflictCursor >= len(m.conflicts) {
		m.conflictForm = nil
		m.finishMerge()
		return nil
	}
	key := m.conflicts[m.conflictCursor]
	values := m.conflictValues[key]
	m.conflictValue = values[0]
	options := make([]huh.Option[string], 0, len(values))
	for _, value := range values {
		options = append(options, huh.NewOption(value, value))
	}
	m.dialogFocus = dialogFocusControl
	m.conflictForm = popup(m.formTheme, huh.NewSelect[string]().
		Title(conflictLabel(key)).
		Description("Select the value to keep").
		Options(options...).
		Value(&m.conflictValue))
	return m.conflictForm.Init()
}

func (m *model) cancelConflict() (tea.Model, tea.Cmd) {
	m.conflictForm = nil
	if m.quitAfterSave {
		return m, tea.Quit
	}
	m.mode = modeList
	m.op = opNone
	m.mergeTargets = nil
	m.dialogFocus = dialogFocusControl
	return m, nil
}

func (m *model) applyConflict() (tea.Model, tea.Cmd) {
	m.conflictForm.GetFocusedField().Blur()
	m.conflictForm.NextField()
	m.conflictForm.NextGroup()
	if m.conflictForm.State != huh.StateCompleted {
		m.dialogFocus = dialogFocusControl
		return m, nil
	}
	key := m.conflicts[m.conflictCursor]
	m.conflictChoice[key] = m.conflictValue
	m.conflictCursor++
	return m, m.openConflictForm()
}

func (m *model) updateActiveConflictForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc", "q", "ctrl+c":
			return m.cancelConflict()
		case "tab", "down":
			if m.dialogFocus == dialogFocusControl {
				m.conflictForm.GetFocusedField().Blur()
				m.dialogFocus = dialogFocusPrimary
			} else {
				cycleDialogAction(&m.dialogFocus, 1, false)
			}
			return m, nil
		case "shift+tab", "up":
			if m.dialogFocus == dialogFocusControl {
				m.conflictForm.GetFocusedField().Blur()
				m.dialogFocus = dialogFocusCancel
			} else {
				cycleDialogAction(&m.dialogFocus, -1, false)
			}
			return m, nil
		case "left", "h":
			if m.dialogFocus != dialogFocusControl {
				selectDialogAction(&m.dialogFocus, dialogFocusPrimary)
				return m, nil
			}
		case "right", "l":
			if m.dialogFocus != dialogFocusControl {
				selectDialogAction(&m.dialogFocus, dialogFocusCancel)
				return m, nil
			}
		case "enter", " ":
			if m.dialogFocus == dialogFocusCancel {
				return m.cancelConflict()
			}
			return m.applyConflict()
		}
		if m.dialogFocus != dialogFocusControl {
			return m, nil
		}
	}
	updated, cmd := m.conflictForm.Update(msg)
	if form, ok := updated.(*huh.Form); ok {
		m.conflictForm = form
	}
	return m, cmd
}
func (m *model) finishMerge() {
	targets := m.targets()
	cards := make([]vcard.Card, len(targets))
	for i, c := range targets {
		cards[i] = c.Card
	}
	merged := contact.Merge(cards, m.conflictChoice)
	book := m.books[m.bookCursor]
	c := contact.Contact{Card: merged, Book: book}
	m.startForm(&c, targets)
	m.form.editing = nil
	m.form.book = m.bookCursor
}

func conflictLabel(key string) string {
	labels := map[string]string{
		vcard.FieldFormattedName: "Formatted name",
		vcard.FieldKind:          "Kind",
		"name-prefix":            "Prefix",
		"name-first":             "First name",
		"name-additional":        "Additional name",
		"name-last":              "Last name",
		"name-suffix":            "Suffix",
		vcard.FieldAnniversary:   "Anniversary",
		vcard.FieldBirthday:      "Birthday",
		"DEATHDATE":              "Death Date",
		vcard.FieldNote:          "Note",
	}
	if label := labels[key]; label != "" {
		return label
	}
	return key
}

func sortStrings(xs []string) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}
