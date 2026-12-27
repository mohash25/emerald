package auth

import "github.com/trustelem/zxcvbn"

const defaultPasswordStrength = 2

// PasswordMeetsRequirements checks the default strength using supported identity fields.
func PasswordMeetsRequirements(password, firstName, canonicalEmail string) bool {
	runes := []rune(password)
	if len(runes) > 128 {
		password = string(runes[:128])
	}
	return zxcvbn.PasswordStrength(password, []string{firstName, canonicalEmail}).Score >= defaultPasswordStrength
}
