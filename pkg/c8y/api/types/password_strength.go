package types

// PasswordStrength is the Cumulocity password-strength classification returned
// by the server and accepted by the password-reset API.
type PasswordStrength string

// The classifications of the strength of a password.
const (
	PasswordStrengthRed    PasswordStrength = "RED"
	PasswordStrengthYellow PasswordStrength = "YELLOW"
	PasswordStrengthGreen  PasswordStrength = "GREEN"
)
