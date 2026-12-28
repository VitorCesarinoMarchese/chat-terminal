package screens

import "github.com/rivo/tview"

func (ui *UI) Login() {
	username, password := "", ""
	form, status := newForm()
	form.
		AddInputField("Username", "", 0, nil, func(value string) { username = value }).
		AddPasswordField("Password", "", 0, '*', func(value string) { password = value }).
		AddFormItem(status).
		AddButton("Login", func() {
			if username == "" || password == "" {
				status.SetText("Username and password are required.")
				return
			}
			if err := ui.Session.Login(username, password); err != nil {
				status.SetText(err.Error())
				return
			}
			ui.ChatMenu()
		}).
		AddButton("Back", ui.Home)
	ui.show("login", formScreen("TUI-Chat login", form))
}

func (ui *UI) Register() {
	username, password, confirmation := "", "", ""
	form, status := newForm()
	form.
		AddInputField("Username", "", 0, nil, func(value string) { username = value }).
		AddPasswordField("Password", "", 0, '*', func(value string) { password = value }).
		AddPasswordField("Confirm password", "", 0, '*', func(value string) { confirmation = value }).
		AddFormItem(status).
		AddButton("Register", func() {
			if username == "" || password == "" {
				status.SetText("Username and password are required.")
				return
			}
			if password != confirmation {
				status.SetText("Password and confirmation must match.")
				return
			}
			if err := ui.Session.Register(username, password); err != nil {
				status.SetText(err.Error())
				return
			}
			ui.ChatMenu()
		}).
		AddButton("Back", ui.Home)
	ui.show("register", formScreen("TUI-Chat register", form))
}

// newForm returns a themed form and a fixed-height status line, so showing a
// message never moves the fields around it.
func newForm() (*tview.Form, *tview.TextView) {
	form := applyTerminalFormTheme(tview.NewForm()).SetButtonsAlign(tview.AlignCenter)
	status := tview.NewTextView().SetLabel("Status").SetSize(2, 0).SetScrollable(false)
	return form, status
}
