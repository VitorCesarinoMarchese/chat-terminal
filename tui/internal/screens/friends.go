package screens

import (
	"strings"

	"github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/VitorCesarinoMarchese/chat-terminal/internal/types"
)

func (ui *UI) AddFriend() {
	username := ""
	form, status := newForm()
	form.
		AddInputField("Username", "", 0, nil, func(value string) { username = strings.TrimSpace(value) }).
		AddFormItem(status).
		AddButton("Send request", func() {
			if username == "" {
				status.SetText("Type a username first.")
				return
			}
			err := ui.Session.Do(func(token string) error {
				return ui.Chat.SendRequest(token, username)
			})
			if err != nil {
				status.SetText(err.Error())
				return
			}
			status.SetText("Request sent to " + username + ".")
		}).
		AddButton("Back", ui.ChatMenu)
	ui.show("addfriend", formScreen("Add friend", form))
}

func (ui *UI) Requests() {
	var requests []services.FriendRequest
	err := ui.Session.Do(func(token string) (err error) {
		requests, err = ui.Chat.ListRequests(token)
		return err
	})
	if err != nil {
		ui.failure("requests", "Friend requests", err)
		return
	}

	items := make([]types.MenuItem, 0, len(requests)+1)
	for _, request := range requests {
		if request.Incoming() {
			items = append(items,
				types.MenuItem{Title: "Accept " + request.Username, Desc: "Become friends", F: func() { ui.answer(request, true) }},
				types.MenuItem{Title: "Reject " + request.Username, Desc: "Dismiss the request", F: func() { ui.answer(request, false) }},
			)
		} else {
			items = append(items, types.MenuItem{Title: request.Username, Desc: "Waiting for an answer"})
		}
	}
	if len(requests) == 0 {
		items = append(items, types.MenuItem{Title: "No pending requests", Desc: "Select to check again", F: ui.Requests})
	}
	ui.show("requests", menuScreen("Friend requests", append(items, ui.back())))
}

func (ui *UI) answer(request services.FriendRequest, accept bool) {
	err := ui.Session.Do(func(token string) error {
		return ui.Chat.AnswerRequest(token, request.ID, accept)
	})
	if err != nil {
		ui.failure("requests", "Friend requests", err)
		return
	}
	ui.Requests()
}
