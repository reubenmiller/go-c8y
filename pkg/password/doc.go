// Package password generates random passwords.
//
// [NewRandomPassword] takes options which set the total length, bounds for
// the length, and the minimum number of digits, upper-case letters,
// lower-case letters and symbols. The characters come from crypto/rand, and
// the password is shuffled before it is returned. The symbol set can be
// restricted to characters which are safe in a URL ([WithURLCompatibleSymbols])
// or in a shell ([WithShellCompatibleSymbols]), or given with
// [WithCustomSymbols].
//
//	pw, err := password.NewRandomPassword(
//		password.WithLength(24),
//		password.WithDigits(4),
//		password.WithURLCompatibleSymbols(2),
//	)
//	if err != nil {
//		return err
//	}
//	fmt.Println(pw)
package password
