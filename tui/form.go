package tui

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// FormFieldVo describes one labelled input of a form.
type FormFieldVo struct {
	Label       string
	Value       string
	Placeholder string
}

// FormDomain is a short form of labelled text inputs with one focused field, an optional explanation and an inline
// validation notice.
type FormDomain struct {
	title       string
	description string
	notice      string
	labels      []string
	inputs      []textinput.Model
	pristine    []bool
	focus       int
}

// NewFormDomain builds the form with the first field focused. A suggested value is replaced by the first typed
// character, so leaving the field alone keeps the suggestion.
func NewFormDomain(title string, fields []FormFieldVo) *FormDomain {
	form := &FormDomain{title: title}
	for _, field := range fields {
		input := textinput.New()
		input.Prompt = ""
		input.Placeholder = field.Placeholder
		input.SetValue(field.Value)
		form.labels = append(form.labels, field.Label)
		form.inputs = append(form.inputs, input)
		form.pristine = append(form.pristine, field.Value != "")
	}
	form.inputs[0].Focus()
	return form
}

func (f *FormDomain) Title() string { return f.title }

func (f *FormDomain) Description() string { return f.description }

// SetDescription sets an explanatory line shown above the form's fields.
func (f *FormDomain) SetDescription(text string) { f.description = text }

func (f *FormDomain) Notice() string { return f.notice }

// SetNotice sets an inline validation message shown below the fields until the user edits.
func (f *FormDomain) SetNotice(text string) { f.notice = text }

func (f *FormDomain) Labels() []string { return f.labels }

func (f *FormDomain) Focused() int { return f.focus }

// Next focuses the next field, wrapping around.
func (f *FormDomain) Next() { f.moveFocus(1) }

// Previous focuses the previous field, wrapping around.
func (f *FormDomain) Previous() { f.moveFocus(-1) }

// Values are the current texts in field order.
func (f *FormDomain) Values() []string {
	values := make([]string, len(f.inputs))
	for index := range f.inputs {
		values[index] = f.inputs[index].Value()
	}
	return values
}

// Input renders one field, with its cursor when focused.
func (f *FormDomain) Input(index int) string { return f.inputs[index].View() }

// Press feeds a key to the focused field.
func (f *FormDomain) Press(key tea.KeyPressMsg) {
	f.notice = ""
	if f.pristine[f.focus] {
		f.pristine[f.focus] = false
		if key.Text != "" || key.String() == "backspace" {
			f.inputs[f.focus].SetValue("")
		}
		if key.String() == "backspace" {
			return
		}
	}
	f.inputs[f.focus], _ = f.inputs[f.focus].Update(key)
}

// Paste feeds pasted text to the focused field; it replaces a suggested value.
func (f *FormDomain) Paste(paste tea.PasteMsg) {
	f.notice = ""
	if f.pristine[f.focus] {
		f.pristine[f.focus] = false
		f.inputs[f.focus].SetValue("")
	}
	f.inputs[f.focus], _ = f.inputs[f.focus].Update(paste)
}

func (f *FormDomain) moveFocus(delta int) {
	f.inputs[f.focus].Blur()
	f.focus = (f.focus + delta + len(f.inputs)) % len(f.inputs)
	f.inputs[f.focus].Focus()
}
