package screens

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/conversation"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	maxMessageLength = 2000
	scrollStep       = 5
)

func (ui *UI) Conversation(chatID int, friend string) {
	ctx, cancel := context.WithCancel(context.Background())

	messages := tview.NewTextView()
	messages.ScrollToEnd()
	status := tview.NewTextView()

	chat := &conversation.Conversation{
		ChatID:  chatID,
		Client:  ui.Chat,
		Session: ui.Session,
		// These run on the network goroutine; only the UI goroutine may touch widgets.
		OnMessages: func(all []services.Message) {
			ui.App.QueueUpdateDraw(func() { messages.SetText(formatMessages(all, time.Now())) })
		},
		OnStatus: func(text string) {
			ui.App.QueueUpdateDraw(func() { status.SetText(text) })
		},
	}

	input := tview.NewInputField().SetLabel("Message").SetAcceptanceFunc(tview.InputFieldMaxLength(maxMessageLength))
	send := func() {
		text := strings.TrimSpace(input.GetText())
		if text == "" {
			return
		}
		// On failure the text stays in the field, ready to be sent again.
		if err := chat.Send(text); err != nil {
			status.SetText(err.Error())
			return
		}
		input.SetText("")
	}
	leave := func() {
		cancel()
		ui.Contacts()
	}

	form := applyTerminalFormTheme(tview.NewForm()).
		AddFormItem(input).
		AddButton("Send", send).
		AddButton("Quit", leave).
		SetButtonsAlign(tview.AlignCenter)

	layout := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(messages, 0, 1, false).
		AddItem(form, 5, 0, true).
		AddItem(status, 1, 0, false)
	layout.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEnter:
			if input.HasFocus() {
				send()
				return nil
			}
		case tcell.KeyEscape:
			leave()
			return nil
		case tcell.KeyPgUp:
			row, _ := messages.GetScrollOffset()
			messages.ScrollTo(max(row-scrollStep, 0), 0)
			return nil
		case tcell.KeyPgDn:
			row, _ := messages.GetScrollOffset()
			_, _, _, height := messages.GetInnerRect()
			if row+scrollStep+height >= messages.GetWrappedLineCount() {
				messages.ScrollToEnd() // Follow new messages again.
			} else {
				messages.ScrollTo(row+scrollStep, 0)
			}
			return nil
		}
		return event
	})

	ui.show("conversation", framed("Chat with "+friend, layout).
		AddText("Enter send | PgUp/PgDn scroll | Esc back", false, tview.AlignCenter, tcell.ColorDefault))
	go chat.Run(ctx)
}

func formatMessages(all []services.Message, now time.Time) string {
	lines := make([]string, len(all))
	for i, message := range all {
		sent := message.Timestamp.Local()
		layout := "15:04"
		if sent.Format(time.DateOnly) != now.Format(time.DateOnly) {
			layout = "02 Jan 15:04"
		}
		lines[i] = fmt.Sprintf("%s %s: %s", sent.Format(layout), message.Username, singleLine(message.Text))
	}
	return strings.Join(lines, "\n")
}

// singleLine stops a message from forging extra lines or sending terminal codes.
func singleLine(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
