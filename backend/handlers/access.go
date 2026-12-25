package handlers

import (
	"context"
	"net/http"
	"strings"

	"pocketsecret/assistant"
	"pocketsecret/config"
	"pocketsecret/gcal"
	"pocketsecret/repository"
)

// CalendarAccess — календарь вместе с тем, чей он: связывает клиента Google и сохранённые доступы.
type CalendarAccess struct {
	*gcal.Client
	links      *repository.GoogleCalendarRepository
	configured bool
}

// NewCalendarAccess собирает доступ к календарям пользователей.
func NewCalendarAccess(cfg config.Config, links *repository.GoogleCalendarRepository) *CalendarAccess {
	var opts []gcal.Option
	if cfg.GoogleStubURL != "" {
		opts = append(opts, gcal.WithBaseURL(cfg.GoogleStubURL+"/calendar/v3"))
	}
	return &CalendarAccess{
		Client: gcal.New(newGoogleOAuthConfig(cfg), opts...),
		links:  links,
		configured: strings.TrimSpace(cfg.GoogleClientID) != "" &&
			strings.TrimSpace(cfg.GoogleClientSecret) != "" &&
			strings.TrimSpace(cfg.GoogleRedirectURI) != "",
	}
}

// Ожидаемые состояния: приложение в этом случае показывает кнопку подключения, а не ошибку.
var (
	errGoogleOff = &assistant.Problem{Status: http.StatusServiceUnavailable, Code: "google_off",
		Message: "Google Календарь пока не настроен на сервере."}
	errGoogleNotLinked = &assistant.Problem{Status: http.StatusConflict, Code: "google_not_linked",
		Message: "Подключите Google Календарь в профиле — тогда дела будут попадать туда."}
)

// account — доступ к календарю пользователя.
func (a *CalendarAccess) account(ctx context.Context, userID int64) (gcal.Account, error) {
	if !a.configured {
		return gcal.Account{}, errGoogleOff
	}
	refresh, err := a.links.RefreshTokenByUserID(ctx, userID)
	if err != nil {
		return gcal.Account{}, err
	}
	if refresh == "" {
		return gcal.Account{}, errGoogleNotLinked
	}
	return gcal.Account{UserID: userID, RefreshToken: refresh}, nil
}
