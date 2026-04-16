package screens

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func Register(switchScreen func(name string)) tview.Primitive {
	username, password, confirmPassword := "", "", ""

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
		AddPasswordField("Confirm password", "", 0, '*', func(value string) {
			confirmPassword = value
		}).
		AddTextView("Pro tip", "You can navigate using tab and shift+tab", 0, 2, true, false).
		AddTextView("Status", "", 0, 2, false, false).
		AddButton("Register", func() {
			if username == "" || password == "" || confirmPassword == "" {
				setStatus("Username and password fields are required.")
				return
			}
			if password != confirmPassword {
				setStatus("Password and confirmation must match.")
				return
			}

			session, err := authClient.Register(username, password)
			if err != nil {
				setStatus("Register failed. Verify username or backend connection.")
				return
			}

			if err := persistAuthSession(session); err != nil {
				setStatus("Register succeeded but local session save failed.")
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
		AddText("TUI-Chat register", true, tview.AlignCenter, tcell.ColorGreen)

	return frame

}
