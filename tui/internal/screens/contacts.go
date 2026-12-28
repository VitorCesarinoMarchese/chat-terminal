package screens

import (
	"errors"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/session"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/types"
)

func (ui *UI) Contacts() {
	var friends []string
	err := ui.Session.Do(func(token string) (err error) {
		friends, err = ui.Chat.ListFriends(token)
		return err
	})
	if err != nil {
		ui.failure("contacts", "Contacts", err)
		return
	}

	items := make([]types.MenuItem, 0, len(friends)+1)
	for _, friend := range friends {
		items = append(items, types.MenuItem{Title: friend, Desc: "Open chat", F: func() { ui.openChat(friend) }})
	}
	if len(friends) == 0 {
		items = append(items, types.MenuItem{Title: "No friends yet", Desc: "Send a friend request", F: ui.AddFriend})
	}
	ui.show("contacts", menuScreen("Contacts", append(items, ui.back())))
}

func (ui *UI) openChat(friend string) {
	var chat services.Chat
	err := ui.Session.Do(func(token string) (err error) {
		chat, err = ui.Chat.OpenDirectChat(token, friend)
		return err
	})
	if err != nil {
		ui.failure("contacts", "Contacts", err)
		return
	}
	ui.Conversation(chat.ID, friend)
}

func (ui *UI) back() types.MenuItem {
	return types.MenuItem{Title: "Back", Desc: "Return to the chat menu", Shortcut: 'q', F: ui.ChatMenu}
}

// failure replaces a page with the reason it could not be loaded.
func (ui *UI) failure(page, title string, err error) {
	if errors.Is(err, session.ErrLoggedOut) {
		ui.show(page, menuScreen(title, []types.MenuItem{
			{Title: "Session expired", Desc: "Log in again", Shortcut: 'l', F: ui.Login},
		}))
		return
	}
	ui.show(page, menuScreen(title, []types.MenuItem{
		{Title: "Something went wrong", Desc: err.Error(), F: ui.ChatMenu},
		ui.back(),
	}))
}
