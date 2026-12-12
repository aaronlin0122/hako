package auth

import "github.com/aaronlin0122/hako/internal/apperr"

// Errors returned to callers. The API layer maps them to HTTP responses.
var (
	ErrInvalidCredentials = apperr.New(apperr.Unauthenticated, "invalid_credentials")
	ErrNotAuthenticated   = apperr.New(apperr.Unauthenticated, "not_authenticated")
	ErrAlreadySetUp       = apperr.New(apperr.Conflict, "already_set_up")
	ErrUsernameTaken      = apperr.New(apperr.Conflict, "username_taken")
	ErrInvalidUsername    = apperr.New(apperr.Invalid, "invalid_username")
	ErrInvalidDisplayName = apperr.New(apperr.Invalid, "invalid_display_name")
	ErrPasswordTooShort   = apperr.New(apperr.Invalid, "password_too_short")
	ErrPasswordTooLong    = apperr.New(apperr.Invalid, "password_too_long")
	ErrInvalidNote        = apperr.New(apperr.Invalid, "invalid_note")
	ErrInviteInvalid      = apperr.New(apperr.Gone, "invite_invalid")
	ErrUserNotFound       = apperr.New(apperr.NotFound, "user_not_found")
	ErrCannotDisableAdmin = apperr.New(apperr.Conflict, "cannot_disable_admin")
	ErrCannotChangeAdmin  = apperr.New(apperr.Conflict, "cannot_change_admin")
	ErrResetInvalid       = apperr.New(apperr.Gone, "reset_invalid")
	// ErrCannotDownload: the friend may use this kind of content on the
	// site but not have its files.
	ErrCannotDownload = apperr.New(apperr.Forbidden, "cannot_download")
)
