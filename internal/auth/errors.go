package auth

import "errors"

// Errors returned to callers. The API layer maps them to HTTP responses.
var (
	ErrInvalidCredentials = errors.New("帳號或密碼不對")
	ErrNotAuthenticated   = errors.New("需要登入")
	ErrAlreadySetUp       = errors.New("已經設定過管理員")
	ErrUsernameTaken      = errors.New("這個帳號已經有人用了")
	ErrInvalidUsername    = errors.New("帳號只能用 3 到 32 個小寫英文字母、數字或底線")
	ErrInvalidDisplayName = errors.New("顯示名稱需要 1 到 40 個字")
	ErrPasswordTooShort   = errors.New("密碼至少要 12 個字")
	ErrPasswordTooLong    = errors.New("密碼最多 256 個字")
	ErrInvalidNote        = errors.New("備註最多 40 個字")
	ErrInviteInvalid      = errors.New("這個連結不能用了")
	ErrUserNotFound       = errors.New("找不到這個使用者")
	ErrCannotDisableAdmin = errors.New("不能停用管理員")
	ErrCannotChangeAdmin  = errors.New("管理員的權限不能改")
	ErrResetInvalid       = errors.New("這個重設密碼連結不能用了")
)
