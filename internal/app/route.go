package app

type Mode int

const (
	ModeGUI Mode = iota
	ModeCLI
	ModeVersion
	ModeHelp
	ModeUnknown
)

// DecideMode routes raw CLI args (without program name) to a run mode.
func DecideMode(args []string) (Mode, string) {
	if len(args) == 0 {
		return ModeGUI, ""
	}
	switch args[0] {
	case "gui":
		return ModeGUI, ""
	case "--version", "-v", "version":
		return ModeVersion, ""
	case "--help", "-h", "help":
		return ModeHelp, ""
	case "list", "kill", "info":
		return ModeCLI, args[0]
	default:
		return ModeUnknown, args[0]
	}
}
