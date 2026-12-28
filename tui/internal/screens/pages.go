package screens

import (
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
	"github.com/rivo/tview"
)

func NewUI(app *tview.Application, manager *session.Manager, chat services.ChatClient) *UI {
	ui := &UI{App: app, Session: manager, Chat: chat, Pages: tview.NewPages()}
	if manager.Username() == "" {
		ui.Home()
	} else {
		ui.ChatMenu()
	}
	return ui
}
