package copilotmodels

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"udit.ca/arcanum/internal/shellenv"
)

// sessionNewID is the JSON-RPC id used for the session/new request whose
// response carries the model catalogue.
const sessionNewID = 2

// acpMaxLineBytes bounds a single JSON-RPC line. The session/new response
// embeds every available skill description and comfortably exceeds bufio's
// default 64KiB limit.
const acpMaxLineBytes = 8 << 20

// acpRequests is the minimal handshake needed to reach session/new: the
// protocol requires initialize first, and session/new is the method whose
// result reports the models this account may actually use.
func acpRequests(cwd string) string {
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":` +
		`{"protocolVersion":1,"clientCapabilities":{"fs":{"readTextFile":false,"writeTextFile":false},"terminal":false}}}`
	newSession := fmt.Sprintf(
		`{"jsonrpc":"2.0","id":%d,"method":"session/new","params":{"cwd":%s,"mcpServers":[]}}`,
		sessionNewID, mustJSONString(cwd),
	)
	return initialize + "\n" + newSession + "\n"
}

// mustJSONString renders s as a JSON string literal. Marshalling a string
// cannot fail, so the error is explicitly discarded.
func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// acpModel is a single entry of the agent's availableModels list.
type acpModel struct {
	ModelID string `json:"modelId"`
	Name    string `json:"name"`
}

// acpModelCatalogue is the models block of the session/new result.
type acpModelCatalogue struct {
	AvailableModels []acpModel `json:"availableModels"`
}

// acpResult is the result payload of the session/new response.
type acpResult struct {
	Models acpModelCatalogue `json:"models"`
}

// acpResponse is the subset of the ACP session/new result we care about.
type acpResponse struct {
	ID     int       `json:"id"`
	Result acpResult `json:"result"`
}

// acpCommand builds the process that speaks ACP. It is a variable so tests can
// substitute a fake agent instead of requiring a real Copilot install.
var acpCommand = defaultACPCommand

// defaultACPCommand launches the CLI through the shell resolved by shellenv so
// it resolves via the user's PATH, matching how arcanum invokes copilot
// elsewhere. POSIX hosts get a login shell; Windows deliberately does not, so
// the inherited PATH survives.
func defaultACPCommand(ctx context.Context, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, shellenv.Path(), shellenv.Args("copilot --acp")...)
	cmd.Dir = dir
	return cmd
}

// runCopilotACP starts the Copilot CLI as an Agent Client Protocol server and
// returns the JSON-RPC line answering session/new.
//
// The agent keeps streaming notifications after answering, so we stop at the
// first matching response and tear the process down rather than reading to EOF.
func runCopilotACP(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, discoveryTimeout)
	defer cancel()

	cmd := acpCommand(ctx, os.TempDir())

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}()

	if _, err := io.WriteString(stdin, acpRequests(cmd.Dir)); err != nil {
		return "", err
	}
	return readACPResponse(stdout)
}

// readACPResponse scans JSON-RPC lines until it finds the session/new reply.
func readACPResponse(r io.Reader) (string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64<<10), acpMaxLineBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var resp acpResponse
		if json.Unmarshal([]byte(line), &resp) != nil {
			continue
		}
		if resp.ID == sessionNewID {
			return line, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("copilot --acp: no session/new response")
}

// ParseModels extracts the available models from an ACP session/new response.
//
// Only models the CLI reports as available are returned: the catalogue
// documented by `copilot help config` lists every identifier the CLI knows,
// including models this account cannot actually use.
func ParseModels(acpOutput string) []Model {
	var models []Model
	seen := make(map[string]bool)

	for _, line := range strings.Split(acpOutput, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var resp acpResponse
		if json.Unmarshal([]byte(line), &resp) != nil {
			continue
		}
		if resp.ID != sessionNewID {
			continue
		}
		for _, m := range resp.Result.Models.AvailableModels {
			if !IsValid(m.ModelID) || seen[m.ModelID] {
				continue
			}
			seen[m.ModelID] = true
			models = append(models, Model{ID: m.ModelID, Name: displayName(m)})
		}
	}
	return models
}

// displayName falls back to the identifier when the agent omits a label.
func displayName(m acpModel) string {
	if name := strings.TrimSpace(m.Name); name != "" {
		return name
	}
	return m.ModelID
}
