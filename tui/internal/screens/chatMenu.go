package screens

import "github.com/VitorCesarinoMarchese/chat-terminal/internal/types"

func (ui *UI) ChatMenu() {
	ui.show("chatmenu", menuScreen("Logged in as "+ui.Session.Username(), []types.MenuItem{
		{Title: "Contacts", Desc: "Chat with your friends", Shortcut: 'c', F: ui.Contacts},
		{Title: "Add friend", Desc: "Send a friend request", Shortcut: 'a', F: ui.AddFriend},
		{Title: "Friend requests", Desc: "Accept or reject requests", Shortcut: 'r', F: ui.Requests},
		{Title: "Log out", Desc: "End the session on this device", Shortcut: 'o', F: func() {
			_ = ui.Session.Logout()
			ui.Home()
		}},
		{Title: "Quit", Desc: "Press to exit", Shortcut: 'q', F: ui.App.Stop},
	}))
}
