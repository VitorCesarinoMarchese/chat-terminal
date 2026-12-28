package screens

import (
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/types"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/widgets"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// UI holds what the screens share.
type UI struct {
	App     *tview.Application
	Session *session.Manager
	Chat    services.ChatClient
	Pages   *tview.Pages
}

// show rebuilds the page before switching, so it never displays stale data.
func (ui *UI) show(name string, screen tview.Primitive) {
	ui.Pages.AddAndSwitchToPage(name, screen, true)
}

func framed(title string, content tview.Primitive) *tview.Frame {
	return tview.NewFrame(content).
		SetBorders(2, 2, 2, 2, 4, 4).
		AddText(title, true, tview.AlignCenter, tcell.ColorGreen)
}

func menuScreen(title string, items []types.MenuItem) tview.Primitive {
	return framed(title, widgets.Menu(items))
}

func formScreen(title string, form *tview.Form) tview.Primitive {
	return framed(title, tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(form, 60, 1, true).
		AddItem(nil, 0, 1, false))
}
