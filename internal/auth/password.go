package auth

import "unicode/utf8"

const (
	minPasswordRunes = 12
	maxPasswordRunes = 256
)

func checkPasswordStrength(pw string) error {
	n := utf8.RuneCountInString(pw)
	if n < minPasswordRunes {
		return ErrPasswordTooShort
	}
	if n > maxPasswordRunes {
		return ErrPasswordTooLong
	}
	return nil
}
