package screens

import "github.com/VitorCesarinoMarchese/chat-terminal/internal/types"

func (ui *UI) Home() {
	ui.show("home", menuScreen("TUI-Chat", []types.MenuItem{
		{Title: "Login", Desc: "If you already have an account", Shortcut: 'l', F: ui.Login},
		{Title: "Register", Desc: "If you are new to TUI-Chat", Shortcut: 'r', F: ui.Register},
		{Title: "Quit", Desc: "Press to exit", Shortcut: 'q', F: ui.App.Stop},
	}))
}
