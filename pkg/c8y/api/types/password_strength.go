package types

// PasswordStrength is the Cumulocity password-strength classification returned
// by the server and accepted by the password-reset API.
type PasswordStrength string

// The classifications of the strength of a password. They are levels, not
// credentials (the NOSONAR marks keep the "hard-coded password" rule quiet).
const (
	PasswordStrengthRed    PasswordStrength = "RED"    // NOSONAR
	PasswordStrengthYellow PasswordStrength = "YELLOW" // NOSONAR
	PasswordStrengthGreen  PasswordStrength = "GREEN"  // NOSONAR
)
