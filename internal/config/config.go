package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

func env(key, defValue string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}

	return defValue
}

func sessionUID() int {
	uid := os.Getuid()
	if uid != 0 {
		return uid
	}

	sudoUID := os.Getenv("SUDO_UID")
	if sudoUID == "" {
		return uid
	}

	parsed, err := strconv.Atoi(sudoUID)
	if err != nil || parsed < 0 {
		return uid
	}

	return parsed
}

func runtimeDir() string {
	if value, ok := os.LookupEnv("XDG_RUNTIME_DIR"); ok && value != "" {
		return value
	}

	uid := sessionUID()
	runUserDir := filepath.Join("/run/user", strconv.Itoa(uid))
	if stat, err := os.Stat(runUserDir); err == nil && stat.IsDir() {
		return runUserDir
	}

	return os.TempDir()
}

func socketPath() string {
	if explicit := os.Getenv("MOUSELESS_SOCKET_PATH"); explicit != "" {
		return explicit
	}

	uid := sessionUID()
	name := fmt.Sprintf("mouseless-%d.sock", uid)
	return filepath.Join(runtimeDir(), name)
}

var ServerSocketPath = socketPath()
