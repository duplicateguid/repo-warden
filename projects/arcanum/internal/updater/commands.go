package updater

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func ghReleaseField(path, jq string) (string, error) {
	output, err := runCommand(ghBinary, apiArgs(path, jq)...)
	if err != nil {
		trimmed := strings.TrimSpace(string(output))
		if trimmed == "" {
			return "", err
		}
		return "", fmt.Errorf("%w: %s", err, trimmed)
	}

	return strings.TrimSpace(string(output)), nil
}

func apiArgs(path, jq string) []string {
	return []string{ghAPICommand, path, ghJQFlag, jq}
}

func runSudo(args ...string) error {
	return runCommandPassthrough(sudoBinary, append([]string{sudoNonInteractive}, args...)...)
}

func defaultRunCommand(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func defaultRunCommandPassthrough(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
