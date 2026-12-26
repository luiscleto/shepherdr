package server

// SideSubmission and SideInsertion open the text for the terminal to the comparison.
func SideSubmission(paths []string, text string) ([]string, error) {
	return uploadTerminalSubmission(paths, text)
}

func SideInsertion(paths []string) ([]string, error) { return uploadTerminalInsertion(paths) }
