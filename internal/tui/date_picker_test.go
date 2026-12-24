package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/emersion/go-vcard"
)

func TestContactDatePickerPreservesOptionalAndLegacyValues(t *testing.T) {
	now := time.Date(2025, time.January, 10, 12, 0, 0, 0, time.UTC)

	empty := newContactDatePicker("", now)
	if got := empty.value(); got != "" {
		t.Fatalf("empty picker value = %q", got)
	}
	empty.moveDays(1)
	if got := empty.value(); got != "2025-01-11" {
		t.Fatalf("selected empty picker value = %q", got)
	}
	empty.clear()
	if got := empty.value(); got != "" {
		t.Fatalf("cleared picker value = %q", got)
	}

	yearless := newContactDatePicker("--01-19", now)
	if got := yearless.value(); got != "--01-19" {
		t.Fatalf("untouched yearless value = %q", got)
	}
	view, _ := yearless.render(DefaultStyles())
	if !strings.Contains(view, "Jan 19 (year unspecified)") {
		t.Fatalf("yearless status missing:\n%s", view)
	}
	yearless.moveDays(1)
	if got := yearless.value(); got != "2025-01-20" {
		t.Fatalf("selected yearless value = %q", got)
	}

	unknown := newContactDatePicker("text=unknown", now)
	view, _ = unknown.render(DefaultStyles())
	if unknown.value() != "text=unknown" || !strings.Contains(view, "Existing: text=unknown") {
		t.Fatalf("unsupported value was not preserved:\n%s", view)
	}

	compact := newContactDatePicker("20100119", now)
	if got := compact.value(); got != "2010-01-19" {
		t.Fatalf("compact date value = %q", got)
	}
}

func TestContactDatePickerNavigatesMonthsAndYears(t *testing.T) {
	month := newContactDatePicker("2025-01-31", time.Time{})
	month.update(tea.KeyMsg{Type: tea.KeyCtrlJ})
	if got := month.value(); got != "2025-02-28" {
		t.Fatalf("Ctrl-J date = %q", got)
	}
	month.update(tea.KeyMsg{Type: tea.KeyCtrlK})
	if got := month.value(); got != "2025-01-28" {
		t.Fatalf("Ctrl-K date = %q", got)
	}

	year := newContactDatePicker("2024-02-29", time.Time{})
	year.update(tea.KeyMsg{Type: tea.KeyCtrlH})
	if got := year.value(); got != "2023-02-28" {
		t.Fatalf("Ctrl-H date = %q", got)
	}
	year.update(tea.KeyMsg{Type: tea.KeyCtrlL})
	if got := year.value(); got != "2024-02-28" {
		t.Fatalf("Ctrl-L date = %q", got)
	}
}

func TestCalendarEnterAppliesTodayToBlankSpecialDates(t *testing.T) {
	for _, key := range []string{vcard.FieldBirthday, vcard.FieldAnniversary, "DEATHDATE"} {
		t.Run(key, func(t *testing.T) {
			card := make(vcard.Card)
			m := &model{mode: modeForm, width: 100, height: 40, form: formState{card: card}}
			rows := m.editorRows()
			for i, row := range rows {
				if row.key == key {
					m.form.cursor = i
					break
				}
			}
			_ = m.openEditorPopup(rows)
			if m.form.datePicker == nil {
				t.Fatalf("%s picker did not open", key)
			}
			want := m.form.datePicker.cursor.Format("2006-01-02")
			_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if got := card.Value(key); got != want {
				t.Fatalf("Enter saved %q, want %q", got, want)
			}
		})
	}
}

func TestCalendarEnterPreservesExistingValuesAndCancel(t *testing.T) {
	card := make(vcard.Card)
	m := &model{mode: modeForm, width: 100, height: 40, form: formState{card: card}}
	open := func() {
		rows := m.editorRows()
		for i, row := range rows {
			if row.key == vcard.FieldAnniversary {
				m.form.cursor = i
				_ = m.openEditorPopup(rows)
				if m.form.datePicker == nil {
					t.Fatal("Anniversary picker did not open")
				}
				return
			}
		}
		t.Fatal("missing Anniversary row")
	}
	open()
	m.form.datePicker.selectDate(time.Date(2025, time.January, 19, 0, 0, 0, 0, time.UTC))
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if _, exists := card[vcard.FieldAnniversary]; exists {
		t.Fatal("Cancel saved an Anniversary")
	}
	open()
	m.form.dialogFocus = dialogFocusDelete
	_, _ = m.activateEditorDialog()
	if _, exists := card[vcard.FieldAnniversary]; exists {
		t.Fatal("Clear saved the highlighted date")
	}
	for _, value := range []string{"--01-19", "text=unknown"} {
		card.SetValue(vcard.FieldAnniversary, value)
		open()
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if got := card.Value(vcard.FieldAnniversary); got != value {
			t.Fatalf("Enter changed existing %q to %q", value, got)
		}
	}
	open()
	m.form.datePicker.selectDate(time.Date(2025, time.January, 20, 0, 0, 0, 0, time.UTC))
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := card.Value(vcard.FieldAnniversary); got != "2025-01-20" {
		t.Fatalf("selected replacement date = %q", got)
	}
}

func TestBirthdayUsesCalendarAndAppliesSelectedDate(t *testing.T) {
	m := &model{mode: modeForm, width: 100, height: 40, form: formState{card: make(vcard.Card)}}
	rows := m.editorRows()
	for i, row := range rows {
		if row.key == vcard.FieldBirthday {
			m.form.cursor = i
			break
		}
	}
	_ = m.openEditorPopup(rows)
	if m.form.datePicker == nil || m.form.activeForm != nil {
		t.Fatalf("Birthday editor is not the calendar picker: %#v", m.form)
	}
	m.form.datePicker.selectDate(time.Date(1815, time.December, 10, 0, 0, 0, 0, time.UTC))
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.form.datePicker != nil {
		t.Fatal("Enter did not close the Birthday calendar")
	}
	if got := m.form.card.Value(vcard.FieldBirthday); got != "1815-12-10" {
		t.Fatalf("Birthday after Enter = %q", got)
	}
}

func TestDeathDatePickerAddsEditsClearsAndPreservesUnsupportedValues(t *testing.T) {
	card := make(vcard.Card)
	card.SetValue("X-DEATHDATE", "legacy")
	m := &model{mode: modeForm, width: 100, height: 40, form: formState{card: card}}
	open := func() {
		rows := m.editorRows()
		for i, row := range rows {
			if row.key == "DEATHDATE" {
				m.form.cursor = i
				_ = m.openEditorPopup(rows)
				if m.form.datePicker == nil || m.form.activeForm != nil {
					t.Fatalf("death date did not open picker: %#v", m.form)
				}
				return
			}
		}
		t.Fatal("missing death date row")
	}
	open()
	m.form.datePicker.selectDate(time.Date(1815, time.December, 10, 0, 0, 0, 0, time.UTC))
	m.submitEditorDialog()
	if got := card.Value("DEATHDATE"); got != "1815-12-10" {
		t.Fatalf("added death date = %q", got)
	}
	card.SetValue("DEATHDATE", "text=unknown")
	open()
	if got := m.form.datePicker.value(); got != "text=unknown" {
		t.Fatalf("untouched text value = %q", got)
	}
	m.submitEditorDialog()
	if got := card.Value("DEATHDATE"); got != "text=unknown" {
		t.Fatalf("saved text value = %q", got)
	}
	card.SetValue("DEATHDATE", "2024-01-02T03:04:05Z")
	open()
	m.submitEditorDialog()
	if got := card.Value("DEATHDATE"); got != "2024-01-02T03:04:05Z" {
		t.Fatalf("saved date-time value = %q", got)
	}
	open()
	m.form.datePicker.selectDate(time.Date(2025, time.January, 19, 0, 0, 0, 0, time.UTC))
	m.submitEditorDialog()
	if got := card.Value("DEATHDATE"); got != "2025-01-19" {
		t.Fatalf("edited death date = %q", got)
	}
	open()
	m.form.dialogFocus = dialogFocusDelete
	_, _ = m.activateEditorDialog()
	if _, exists := card["DEATHDATE"]; exists {
		t.Fatalf("Clear retained death date: %#v", card["DEATHDATE"])
	}
	if got := card.Value("X-DEATHDATE"); got != "legacy" {
		t.Fatalf("private extension changed = %q", got)
	}
}

func TestCalendarMouseSelectsAndClearsDate(t *testing.T) {
	card := make(vcard.Card)
	card.SetValue(vcard.FieldBirthday, "2000-01-01")
	m := &model{
		mode: modeForm, width: 100, height: 40, mouse: &mouseState{},
		form: formState{
			card: card, activeRow: editorRow{key: vcard.FieldBirthday, label: "Birthday"},
			datePicker: newContactDatePicker("2000-01-01", time.Date(2025, time.January, 10, 0, 0, 0, 0, time.UTC)),
		},
	}
	view := m.View()
	if strings.Contains(view, "[ Today ]") || strings.Contains(view, "[ Clear ]") {
		t.Fatalf("calendar retains inline Today/Clear controls:\n%s", view)
	}
	var day, clear mouseHit
	for _, hit := range m.mouse.hits {
		switch {
		case hit.kind == mouseDateDay && hit.day.Day() == 19:
			day = hit
		case hit.kind == mouseDialogAction && hit.focus == dialogFocusDelete:
			clear = hit
		}
	}
	if day.kind == 0 || clear.kind == 0 {
		t.Fatalf("calendar mouse targets missing: %#v", m.mouse.hits)
	}
	_, _ = m.updateMouse(tea.MouseEvent{X: day.rect.x, Y: day.rect.y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if got := m.form.datePicker.value(); got != "2000-01-19" {
		t.Fatalf("mouse-selected date = %q", got)
	}
	_, _ = m.updateMouse(tea.MouseEvent{X: clear.rect.x, Y: clear.rect.y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.form.datePicker != nil || m.form.card.Value(vcard.FieldBirthday) != "" {
		t.Fatalf("Clear did not clear and close the picker: %#v", m.form)
	}
}

func TestCalendarKeyboardClearAction(t *testing.T) {
	card := make(vcard.Card)
	card.SetValue(vcard.FieldAnniversary, "2000-01-01")
	m := &model{
		mode: modeForm,
		form: formState{
			card: card, activeRow: editorRow{key: vcard.FieldAnniversary, label: "Anniversary"},
			datePicker: newContactDatePicker("2000-01-01", time.Date(2025, time.January, 10, 0, 0, 0, 0, time.UTC)),
		},
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	if got := m.form.datePicker.value(); got != "2000-01-01" {
		t.Fatalf("removed calendar shortcuts changed the date to %q", got)
	}
	for range 3 {
		_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	}
	if m.form.dialogFocus != dialogFocusDelete {
		t.Fatalf("third Tab focus = %v, want Clear", m.form.dialogFocus)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if m.form.dialogFocus != dialogFocusDelete {
		t.Fatalf("h/l action focus = %v, want Clear", m.form.dialogFocus)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.form.datePicker != nil || m.form.card.Value(vcard.FieldAnniversary) != "" {
		t.Fatalf("keyboard Clear did not clear and close the picker: %#v", m.form)
	}
}

func TestCalendarMouseNavigatesMonthsAndYears(t *testing.T) {
	m := &model{
		mode: modeForm, width: 100, height: 40, mouse: &mouseState{},
		form: formState{
			card: make(vcard.Card), activeRow: editorRow{key: vcard.FieldBirthday, label: "Birthday"},
			datePicker: newContactDatePicker("2024-02-29", time.Time{}),
		},
	}
	view := m.View()
	if !strings.Contains(view, "« ‹ › »") {
		t.Fatalf("calendar navigation controls missing:\n%s", view)
	}

	for _, step := range []struct {
		kind mouseTarget
		want string
	}{
		{mouseDateNextYear, "2025-02-28"},
		{mouseDatePreviousMonth, "2025-01-28"},
		{mouseDateNextMonth, "2025-02-28"},
		{mouseDatePreviousYear, "2024-02-28"},
	} {
		var target mouseHit
		for _, hit := range m.mouse.hits {
			if hit.kind == step.kind {
				target = hit
				break
			}
		}
		if target.kind == 0 {
			t.Fatalf("calendar mouse target %d missing: %#v", step.kind, m.mouse.hits)
		}
		_, _ = m.updateMouse(tea.MouseEvent{X: target.rect.x, Y: target.rect.y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
		if got := m.form.datePicker.value(); got != step.want {
			t.Fatalf("mouse target %d date = %q, want %q", step.kind, got, step.want)
		}
	}
}
