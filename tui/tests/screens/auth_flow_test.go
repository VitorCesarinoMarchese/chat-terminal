package screens_test

import (
	"errors"
	"strings"
	"testing"

	internaldb "github.com/VitorCesarinoMarchese/chat-terminal/internal/db"
	internalmodels "github.com/VitorCesarinoMarchese/chat-terminal/internal/models"
	internalscreens "github.com/VitorCesarinoMarchese/chat-terminal/internal/screens"
	internalservices "github.com/VitorCesarinoMarchese/chat-terminal/internal/services"
	"github.com/rivo/tview"
)

func TestLoginSuccessPersistsUserAndRoutesToChatMenu(t *testing.T) {
	setupScreenTestDB(t, true)
	fake := &fakeAuthClient{
		loginResult: internalservices.AuthSession{
			Username:     "alice@example.com",
			AccessToken:  "access-from-api",
			RefreshToken: "refresh-from-api",
			UserID:       42,
		},
	}
	useFakeAuthClient(t, fake)

	app := tview.NewApplication()
	var route string
	login := internalscreens.Login(app, func(name string) {
		route = name
	})

	form := formFromScreen(t, login)
	setFormInput(t, form, "Username", "alice@example.com")
	setFormInput(t, form, "Password", "password")
	pressFormButton(t, form, 0)

	if route != "chatmenu" {
		t.Fatalf("expected successful login route to chatmenu, got %q", route)
	}
	if fake.loginCalls != 1 {
		t.Fatalf("expected exactly one login API call, got %d", fake.loginCalls)
	}

	dbu, err := internaldb.GetDB()
	if err != nil {
		t.Fatalf("GetDB() failed: %v", err)
	}

	var user internalmodels.User
	if queryErr := dbu.Where("username = ?", "alice@example.com").First(&user).Error; queryErr != nil {
		t.Fatalf("expected user to be persisted after login: %v", queryErr)
	}

	if user.Jwt != "access-from-api" || user.JwtRefresh != "refresh-from-api" {
		t.Fatalf("expected jwt fields to match submitted password, got jwt=%q refresh=%q", user.Jwt, user.JwtRefresh)
	}
}

func TestLoginShowsErrorAndStaysOnScreenWhenAPIReturnsError(t *testing.T) {
	setupScreenTestDB(t, true)
	fake := &fakeAuthClient{
		loginErr: errors.New("unauthorized"),
	}
	useFakeAuthClient(t, fake)

	app := tview.NewApplication()
	var route string
	login := internalscreens.Login(app, func(name string) {
		route = name
	})

	form := formFromScreen(t, login)
	setFormInput(t, form, "Username", "any@example.com")
	setFormInput(t, form, "Password", "any-password")
	pressFormButton(t, form, 0)

	if route != "" {
		t.Fatalf("expected login to stay on same screen on api error, got route %q", route)
	}
	if fake.loginCalls != 1 {
		t.Fatalf("expected exactly one login API call, got %d", fake.loginCalls)
	}
	status := strings.TrimSpace(formTextViewByLabel(t, form, "Status").GetText(false))
	if status == "" {
		t.Fatalf("expected visible status message on login API error")
	}
}

func TestLoginShowsErrorAndStaysOnScreenWhenPersistenceFails(t *testing.T) {
	setupScreenTestDB(t, false)
	fake := &fakeAuthClient{
		loginResult: internalservices.AuthSession{
			Username:     "missing-table@example.com",
			AccessToken:  "access",
			RefreshToken: "refresh",
			UserID:       1,
		},
	}
	useFakeAuthClient(t, fake)

	app := tview.NewApplication()
	var route string
	login := internalscreens.Login(app, func(name string) {
		route = name
	})

	form := formFromScreen(t, login)
	setFormInput(t, form, "Username", "missing-table@example.com")
	setFormInput(t, form, "Password", "token")
	pressFormButton(t, form, 0)

	if route != "" {
		t.Fatalf("expected login to stay on same screen when persistence fails, got route %q", route)
	}
	status := strings.TrimSpace(formTextViewByLabel(t, form, "Status").GetText(false))
	if status == "" {
		t.Fatalf("expected visible status message when persistence fails")
	}
}

func TestLoginEdgeCaseEmptyCredentialsShowsValidationAndSkipsAPICall(t *testing.T) {
	setupScreenTestDB(t, true)
	fake := &fakeAuthClient{
		loginErr: errors.New("invalid payload"),
	}
	useFakeAuthClient(t, fake)

	app := tview.NewApplication()
	var route string
	login := internalscreens.Login(app, func(name string) {
		route = name
	})

	form := formFromScreen(t, login)
	pressFormButton(t, form, 0)

	if route != "" {
		t.Fatalf("expected empty credential login edge path to stay on screen, got route %q", route)
	}
	if fake.loginCalls != 0 {
		t.Fatalf("expected zero login calls in empty credential edge path, got %d", fake.loginCalls)
	}
	status := strings.TrimSpace(formTextViewByLabel(t, form, "Status").GetText(false))
	if status == "" {
		t.Fatalf("expected visible status message for empty credentials")
	}
}

func TestRegisterSuccessPersistsUserAndRoutesToChatMenu(t *testing.T) {
	setupScreenTestDB(t, true)
	fake := &fakeAuthClient{
		registerResult: internalservices.AuthSession{
			Username:     "register@example.com",
			AccessToken:  "register-access",
			RefreshToken: "register-refresh",
			UserID:       77,
		},
	}
	useFakeAuthClient(t, fake)

	var route string
	register := internalscreens.Register(func(name string) {
		route = name
	})
	form := formFromScreen(t, register)
	setFormInput(t, form, "Username", "register@example.com")
	setFormInput(t, form, "Password", "password")
	setFormInput(t, form, "Confirm password", "password")
	pressFormButton(t, form, 0)

	if route != "chatmenu" {
		t.Fatalf("expected successful register route to chatmenu, got %q", route)
	}
	if fake.registerCalls != 1 {
		t.Fatalf("expected one register API call, got %d", fake.registerCalls)
	}

	dbu, err := internaldb.GetDB()
	if err != nil {
		t.Fatalf("GetDB() failed: %v", err)
	}
	var user internalmodels.User
	if queryErr := dbu.Where("username = ?", "register@example.com").First(&user).Error; queryErr != nil {
		t.Fatalf("expected persisted registered user: %v", queryErr)
	}
	if user.Jwt != "register-access" || user.JwtRefresh != "register-refresh" {
		t.Fatalf("unexpected tokens for registered user: %q / %q", user.Jwt, user.JwtRefresh)
	}
}

func TestRegisterErrorShowsStatusAndStaysOnScreen(t *testing.T) {
	setupScreenTestDB(t, true)
	fake := &fakeAuthClient{
		registerErr: errors.New("username already in use"),
	}
	useFakeAuthClient(t, fake)

	var route string
	register := internalscreens.Register(func(name string) {
		route = name
	})
	form := formFromScreen(t, register)
	setFormInput(t, form, "Username", "dup@example.com")
	setFormInput(t, form, "Password", "password")
	setFormInput(t, form, "Confirm password", "password")
	pressFormButton(t, form, 0)

	if route != "" {
		t.Fatalf("expected register failure to stay on screen, got route %q", route)
	}
	status := strings.TrimSpace(formTextViewByLabel(t, form, "Status").GetText(false))
	if status == "" {
		t.Fatalf("expected visible status message on register error")
	}
}

func TestRegisterEdgeCaseMismatchedPasswordsShowsValidationWithoutAPICall(t *testing.T) {
	setupScreenTestDB(t, true)
	fake := &fakeAuthClient{}
	useFakeAuthClient(t, fake)

	var route string
	register := internalscreens.Register(func(name string) {
		route = name
	})
	form := formFromScreen(t, register)
	setFormInput(t, form, "Username", "edge@example.com")
	setFormInput(t, form, "Password", "password")
	setFormInput(t, form, "Confirm password", "different")
	pressFormButton(t, form, 0)

	if route != "" {
		t.Fatalf("expected mismatched-password edge path to stay on screen, got route %q", route)
	}
	if fake.registerCalls != 0 {
		t.Fatalf("expected no register API calls for mismatched passwords, got %d", fake.registerCalls)
	}
	status := strings.TrimSpace(formTextViewByLabel(t, form, "Status").GetText(false))
	if status == "" {
		t.Fatalf("expected visible status message for mismatched passwords")
	}
}
