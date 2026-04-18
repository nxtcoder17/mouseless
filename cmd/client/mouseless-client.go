package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/nxtcoder17/fastlog"
	"github.com/nxtcoder17/mouseless/internal/config"
	"net/http"
	"os"
	"os/exec"
)

var logger fastlog.Logger

type PickerTarget struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Label string `json:"label"`
	Moved bool   `json:"moved"`
}

type ActionRequest struct {
	Command string       `json:"command"`
	Target  PickerTarget `json:"target"`
}

type ActionResponse struct {
	OK      bool         `json:"ok"`
	Error   string       `json:"error"`
	Command string       `json:"command"`
	Button  string       `json:"button"`
	Target  PickerTarget `json:"target"`
}

func normalizeActionCommand(raw string) (string, error) {
	switch raw {
	case "", "left", "left-click":
		return "left-click", nil
	case "right", "right-click":
		return "right-click", nil
	case "middle", "middle-click":
		return "middle-click", nil
	case "drag":
		return "drag", nil
	default:
		return "", fmt.Errorf("unsupported click command: %s", raw)
	}
}

func runPicker(ctx context.Context) (*PickerTarget, error) {
	scriptPath := os.Getenv("MOUSELESS_GTK_SCRIPT")
	if scriptPath == "" {
		scriptPath = "mouseless.gjs"
	}

	cmd := exec.CommandContext(ctx, "gjs", scriptPath, "--pick-once")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("picker command failed: %w, stderr=%s", err, stderr.String())
	}

	output := bytes.TrimSpace(stdout.Bytes())
	if len(output) == 0 {
		return nil, fmt.Errorf("picker returned empty output, stderr=%s", stderr.String())
	}

	target := &PickerTarget{}
	if err := json.Unmarshal(output, target); err != nil {
		return nil, fmt.Errorf("failed to parse picker output: %w, output=%s, stderr=%s", err, string(output), stderr.String())
	}

	return target, nil
}

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "--debug")

	flag.Parse()

	logger = fastlog.New().DebugMode(debug).Console()
	logger.Info("Resolved socket path", "socket.path", config.ServerSocketPath)

	client := NewHTTPClient()
	ctx := context.TODO()

	resp, err := client.Do(ctx, http.MethodGet, "/ping")
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	logger.Info("GOT", "response.status", resp.Status)

	args := flag.Args()
	if len(args) == 0 {
		panic(fmt.Errorf("specify at least one command"))
	}

	switch args[0] {
	case "click":
		rawCommand := "left"
		if len(args) > 1 {
			rawCommand = args[1]
		}

		command, err := normalizeActionCommand(rawCommand)
		if err != nil {
			panic(err)
		}

		target, err := runPicker(ctx)
		if err != nil {
			panic(err)
		}

		payload, err := json.Marshal(ActionRequest{
			Command: command,
			Target:  *target,
		})
		if err != nil {
			panic(err)
		}

		actionResp, err := client.Do(ctx, http.MethodPost, "/action", RequestOptions{Body: payload})
		if err != nil {
			panic(err)
		}
		defer actionResp.Body.Close()

		if actionResp.StatusCode != http.StatusOK {
			panic(fmt.Errorf("action failed: status=%s", actionResp.Status))
		}

		var actionBody ActionResponse
		if err := json.NewDecoder(actionResp.Body).Decode(&actionBody); err != nil {
			panic(err)
		}

		if !actionBody.OK {
			panic(fmt.Errorf("action failed: %s", actionBody.Error))
		}

		logger.Info("[action] done", "command", actionBody.Command, "button", actionBody.Button, "target.label", actionBody.Target.Label, "target.x", actionBody.Target.X, "target.y", actionBody.Target.Y, "target.moved", actionBody.Target.Moved)
	default:
		panic(fmt.Errorf("unknown command: %s", args[0]))
	}
}
