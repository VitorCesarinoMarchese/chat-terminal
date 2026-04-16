package screens

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func Login(app *tview.Application, switchScreen func(name string)) tview.Primitive {
	username, password := "", ""

	form := applyTerminalFormTheme(tview.NewForm())
	setStatus := func(message string) {
		statusItem := form.GetFormItemByLabel("Status")
		statusView, ok := statusItem.(*tview.TextView)
		if !ok {
			return
		}
		statusView.SetText(message)
	}

	form.
		AddInputField("Username", "", 0, nil, func(value string) {
			username = value
		}).
		AddPasswordField("Password", "", 0, '*', func(value string) {
			password = value
		}).
		AddTextView("Pro tip", "You can navigate using tab and shift+tab", 0, 2, true, false).
		AddTextView("Status", "", 0, 2, false, false).
		AddButton("Login", func() {
			if username == "" || password == "" {
				setStatus("Username and password are required.")
				return
			}

			session, err := authClient.Login(username, password)
			if err != nil {
				setStatus("Login failed. Check credentials or backend connection.")
				return
			}

			if err := persistAuthSession(session); err != nil {
				setStatus("Login succeeded but local session save failed.")
				return
			}

			setStatus("")
			switchScreen("chatmenu")
		}).
		AddButton("Quit", func() {
			switchScreen("auth")
		}).
		SetButtonsAlign(tview.AlignCenter)
	flex := tview.NewFlex().AddItem(nil, 0, 1, false).
		AddItem(form, 40, 1, true).
		AddItem(nil, 0, 1, false)

	frame := tview.NewFrame(flex).
		SetBorders(2, 2, 2, 2, 4, 4).
		AddText("TUI-Chat login", true, tview.AlignCenter, tcell.ColorGreen)

	return frame
}
