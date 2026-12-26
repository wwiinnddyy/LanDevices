//go:build !windows && !linux && !darwin

package remote

func platformBinaryNames() []string {
	return []string{"crossdesk"}
}

func platformBinaryCandidates(string) []pathCandidate {
	return nil
}

func platformServicePath(string) string {
	return ""
}

func platformConfigCandidates(string) []string {
	return nil
}
