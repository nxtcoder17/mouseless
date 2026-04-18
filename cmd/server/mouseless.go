package main

import (
	"context"
	"flag"
	"fmt"
	evdev "github.com/holoplot/go-evdev"
	"github.com/nxtcoder17/fastlog"
	errors "github.com/nxtcoder17/go.errors"
	"github.com/nxtcoder17/ivy"
	"github.com/nxtcoder17/mouseless/internal/config"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

var (
	logger fastlog.Logger
)

type PickerTarget struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Label string `json:"label"`
	Moved bool   `json:"moved"`
}

type ActionRequest struct {
	Command    string       `json:"command"`
	Target     PickerTarget `json:"target"`
	DurationMS int32        `json:"duration_ms,omitempty"`
}

const maxAbsCoordinate = 200000
const defaultDragDurationMS int32 = 300

func clickButtonCode(button string) (evdev.EvCode, error) {
	switch button {
	case "", "left":
		return evdev.BTN_LEFT, nil
	case "right":
		return evdev.BTN_RIGHT, nil
	case "middle":
		return evdev.BTN_MIDDLE, nil
	default:
		return 0, errors.New("unsupported click button").KV("button", button)
	}
}

func writeMouseEvent(mouse *evdev.InputDevice, t evdev.EvType, code evdev.EvCode, value int32) error {
	evTime := syscall.NsecToTimeval(time.Now().UnixNano())

	if err := mouse.WriteOne(&evdev.InputEvent{Time: evTime, Type: t, Code: code, Value: value}); err != nil {
		return errors.New("failed to write input event").KV("event.type", t).KV("event.code", code).KV("event.value", value).Wrap(err)
	}

	if err := mouse.WriteOne(&evdev.InputEvent{Time: evTime, Type: evdev.EV_SYN, Code: evdev.SYN_REPORT, Value: 0}); err != nil {
		return errors.New("failed to write syn report").Wrap(err)
	}

	return nil
}

func performButtonPress(mouse *evdev.InputDevice, button string) error {
	code, err := clickButtonCode(button)
	if err != nil {
		return err
	}

	logger.Debug("emitting mouse button press", "button", button, "code", code)

	if err := writeMouseEvent(mouse, evdev.EV_KEY, code, 1); err != nil {
		return errors.New("failed to press mouse button").KV("button", button).Wrap(err)
	}

	return nil
}

func performButtonRelease(mouse *evdev.InputDevice, button string) error {
	code, err := clickButtonCode(button)
	if err != nil {
		return err
	}

	logger.Debug("emitting mouse button release", "button", button, "code", code)

	if err := writeMouseEvent(mouse, evdev.EV_KEY, code, 0); err != nil {
		return errors.New("failed to release mouse button").KV("button", button).Wrap(err)
	}

	return nil
}

func performClick(mouse *evdev.InputDevice, button string) error {
	if err := performButtonPress(mouse, button); err != nil {
		return err
	}

	time.Sleep(12 * time.Millisecond)

	if err := performButtonRelease(mouse, button); err != nil {
		return err
	}

	return nil
}

func performDrag(mouse *evdev.InputDevice, durationMS int32) error {
	if durationMS <= 0 {
		durationMS = defaultDragDurationMS
	}

	if err := performButtonPress(mouse, "left"); err != nil {
		return errors.New("failed to start drag").Wrap(err)
	}

	time.Sleep(time.Duration(durationMS) * time.Millisecond)

	if err := performButtonRelease(mouse, "left"); err != nil {
		return errors.New("failed to finish drag").Wrap(err)
	}

	return nil
}

func validateActionRequest(req ActionRequest) error {
	if req.Command == "" {
		return errors.New("command is required")
	}

	switch req.Command {
	case "left-click", "right-click", "middle-click", "drag":
	default:
		return errors.New("unsupported command").KV("command", req.Command)
	}

	if req.Command == "drag" && req.DurationMS < 0 {
		return errors.New("duration_ms must be >= 0").KV("duration_ms", req.DurationMS)
	}

	if req.Command != "drag" {
		button := "left"
		switch req.Command {
		case "right-click":
			button = "right"
		case "middle-click":
			button = "middle"
		}

		if _, err := clickButtonCode(button); err != nil {
			return err
		}
	}

	if req.Target.X < -maxAbsCoordinate || req.Target.X > maxAbsCoordinate {
		return errors.New("target x coordinate out of bounds").KV("target.x", req.Target.X)
	}

	if req.Target.Y < -maxAbsCoordinate || req.Target.Y > maxAbsCoordinate {
		return errors.New("target y coordinate out of bounds").KV("target.y", req.Target.Y)
	}

	if req.Target.Label != "" {
		if len(req.Target.Label) != 2 {
			return errors.New("target label must be 2 chars").KV("target.label", req.Target.Label)
		}

		for i := 0; i < len(req.Target.Label); i++ {
			if req.Target.Label[i] < 'a' || req.Target.Label[i] > 'z' {
				return errors.New("target label must be lowercase ascii letters").KV("target.label", req.Target.Label)
			}
		}
	}

	return nil
}

func executeAction(mouse *evdev.InputDevice, req ActionRequest) error {
	switch req.Command {
	case "left-click":
		return performClick(mouse, "left")
	case "right-click":
		return performClick(mouse, "right")
	case "middle-click":
		return performClick(mouse, "middle")
	case "drag":
		return performDrag(mouse, req.DurationMS)
	default:
		return errors.New("unsupported command").KV("command", req.Command)
	}
}

func actionButton(command string) string {
	switch command {
	case "right-click":
		return "right"
	case "middle-click":
		return "middle"
	default:
		return "left"
	}
}

func isMouse(dev *evdev.InputDevice) bool {
	rel := dev.CapableEvents(evdev.EV_REL)
	keys := dev.CapableEvents(evdev.EV_KEY)

	relMap := map[evdev.EvCode]bool{}
	for _, c := range rel {
		relMap[c] = true
	}

	keyMap := map[evdev.EvCode]bool{}
	for _, c := range keys {
		keyMap[c] = true
	}

	hasRelXY := relMap[evdev.REL_X] && relMap[evdev.REL_Y]
	hasMouseBtn := keyMap[evdev.BTN_LEFT] || keyMap[evdev.BTN_RIGHT] || keyMap[evdev.BTN_MIDDLE]

	return hasRelXY && hasMouseBtn
}

func findMouse() (*evdev.InputDevice, error) {
	devicePaths, err := evdev.ListDevicePaths()
	if err != nil {
		return nil, errors.New("failed to list input devices").Wrap(err)
	}

	for _, devpath := range devicePaths {
		dev, err := evdev.Open(devpath.Path)
		if err != nil {
			logger.Debug("failed to open device", "path", devpath.Path, "error", err)
			continue
		}

		if !isMouse(dev) {
			dev.Close()
			continue
		}

		name, _ := dev.Name()
		logger.Info("Selecting Mouse device", "name", name, "path", devpath.Path)

		clonedDev, err := evdev.CloneDevice(fmt.Sprintf("CLONE - %s", name), dev)
		if err != nil {
			return nil, errors.New("Failed to clone input device").KV("device.name", name).Wrap(err)
		}

		return clonedDev, nil
	}

	return nil, errors.New("No Mouse Devices found")
}

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "--debug")

	logger = fastlog.New().DebugMode(debug).Console()
	logger.Info("Resolved socket path", "socket.path", config.ServerSocketPath)

	mouse, err := findMouse()
	if err != nil {
		logger.Error("failed to find mouse", "err", err)
		panic(err)
	}
	defer mouse.Close()

	ctx, cf := signal.NotifyContext(context.TODO(), syscall.SIGINT, syscall.SIGTERM)
	defer cf()

	router := ivy.NewRouter()

	router.Get("/ping", func(c *ivy.Context) error {
		return c.SendStatus(http.StatusOK)
	})

	router.Post("/action", func(c *ivy.Context) error {
		var req ActionRequest
		if err := c.BodyParser(&req); err != nil {
			return c.Status(http.StatusBadRequest).SendJSON(map[string]any{
				"ok":    false,
				"error": "invalid action request payload",
			})
		}

		if err := validateActionRequest(req); err != nil {
			return c.Status(http.StatusBadRequest).SendJSON(map[string]any{
				"ok":    false,
				"error": err.Error(),
			})
		}

		logger.Info("action request received", "command", req.Command, "target.label", req.Target.Label, "target.x", req.Target.X, "target.y", req.Target.Y, "target.moved", req.Target.Moved, "duration_ms", req.DurationMS)

		if err := executeAction(mouse, req); err != nil {
			logger.Error("action request failed", "err", err)
			return c.Status(http.StatusInternalServerError).SendJSON(map[string]any{
				"ok":    false,
				"error": err.Error(),
			})
		}

		logger.Info("action request applied", "command", req.Command, "button", actionButton(req.Command))

		return c.Status(http.StatusOK).SendJSON(map[string]any{
			"ok":      true,
			"command": req.Command,
			"button":  actionButton(req.Command),
			"target":  req.Target,
		})
	})

	server := NewHTTPServer(router)

	go func() {
		if err := server.Start(); err != nil {
			panic(err)
		}
	}()

	<-ctx.Done()
	server.Stop(ctx)
}
