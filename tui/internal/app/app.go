package app

import (
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/screens"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type App struct {
	tviewApp *tview.Application
}

func NewApp() *App {
	applyTerminalGlobalTheme()
	app := tview.NewApplication()
	manager := session.NewManager(services.NewHTTPAuthClient())
	manager.Resume()
	ui := screens.NewUI(app, manager, services.NewHTTPChatClient())

	app.SetRoot(ui.Pages, true)

	return &App{tviewApp: app}
}

func applyTerminalGlobalTheme() {
	tview.Styles.PrimitiveBackgroundColor = tcell.ColorDefault
	tview.Styles.ContrastBackgroundColor = tcell.ColorDefault
	tview.Styles.MoreContrastBackgroundColor = tcell.ColorDefault
	tview.Styles.PrimaryTextColor = tcell.ColorDefault
	tview.Styles.SecondaryTextColor = tcell.ColorDefault
}

func (a *App) Run() error {
	return a.tviewApp.Run()
}
