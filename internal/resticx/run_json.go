package resticx

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"sync"

	"github.com/mike503/resticle/internal/output"
)

// RunJSON runs restic with stdout/stderr captured and re-emitted as JSONL
// envelopes on stdout so the stream stays machine-readable.
func RunJSON(binary string, env []string, repo string, args ...string) (int, error) {
	cmd := exec.Command(binary, args...)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 1, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return 1, err
	}

	if err := cmd.Start(); err != nil {
		return 1, err
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		pumpJSONLines(stdout, repo, "info") // restic stdout → info
	}()
	go func() {
		defer wg.Done()
		pumpJSONLines(stderr, repo, "warn") // restic stderr → warn
	}()
	wg.Wait()

	err = cmd.Wait()
	if err == nil {
		return 0, nil
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), nil
	}
	return 1, err
}

type resticLineEvent struct {
	Event   string          `json:"event"` // "restic"
	Repo    string          `json:"repo,omitempty"`
	Level   string          `json:"level"` // info | warn
	Message string          `json:"message,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func pumpJSONLines(r io.Reader, repo, level string) {
	sc := bufio.NewScanner(r)
	// restic JSON status lines can be large
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			continue
		}
		ev := resticLineEvent{
			Event: "restic",
			Repo:  repo,
			Level: level,
		}
		if len(line) > 0 && (line[0] == '{' || line[0] == '[') && json.Valid([]byte(line)) {
			ev.Data = json.RawMessage(line)
		} else {
			ev.Message = line
		}
		_ = output.Encode(ev)
	}
}
