package app

// clipboardWarning returns a message explaining why copying with `c` will not
// work in this terminal, or "" when there is no reason to think it won't.
//
// OSC 52 is fire-and-forget: the terminal never replies, so kvx cannot detect
// support. Only terminals known for certain not to implement it are named
// here — guessing wrongly would nag people whose copy works fine.
func clipboardWarning(termProgram string) string {
	switch termProgram {
	case "Apple_Terminal":
		return "macOS Terminal ignores clipboard escapes"
	default:
		return ""
	}
}
