package state

import "telegrammost/internal/domain"

type preferences = domain.Preferences
type savedSession = domain.SavedSession
type uiState = domain.UIState
type chatListPreferences = domain.ChatListPreferences

var quietDurations = domain.QuietDurations
var muted = domain.Muted
var validUIState = domain.ValidUIState
