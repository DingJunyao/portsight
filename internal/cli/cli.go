package cli

// Run executes a CLI subcommand and returns the process exit code.
func Run(sub string, args []string) int {
	switch sub {
	case "list":
		return runList(args)
	case "info":
		return runInfo(args)
	case "kill":
		return runKill(args)
	}
	return 0
}
