package supervisor

import (
	"os"
	"strings"
)

// writeEnvVar atomically sets KEY=value in the given .env file.
func writeEnvVar(envFilePath, key, value string) error {
	content, _ := os.ReadFile(envFilePath)
	lines := strings.Split(string(content), "\n")

	prefix := key + "="
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) {
			lines[i] = prefix + value
			replaced = true
			break
		}
	}
	if !replaced {
		// Remove trailing empty lines then append
		for len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, prefix+value)
	}

	newContent := strings.Join(lines, "\n") + "\n"
	tmp := envFilePath + ".tmp"
	if err := os.WriteFile(tmp, []byte(newContent), 0600); err != nil {
		return err
	}
	return os.Rename(tmp, envFilePath)
}
