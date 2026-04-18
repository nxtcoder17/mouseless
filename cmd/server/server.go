package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	errors "github.com/nxtcoder17/go.errors"

	"github.com/nxtcoder17/fastlog"
	"github.com/nxtcoder17/mouseless/internal/config"
)

type HTTPServer struct {
	logger     fastlog.Logger
	socketPath string
	server     *http.Server
	handler    http.Handler
}

func socketOwnerFromSudo() (int, int, bool) {
	if os.Geteuid() != 0 {
		return 0, 0, false
	}

	sudoUID := os.Getenv("SUDO_UID")
	sudoGID := os.Getenv("SUDO_GID")
	if sudoUID == "" || sudoGID == "" {
		return 0, 0, false
	}

	uid, err := strconv.Atoi(sudoUID)
	if err != nil || uid < 0 {
		return 0, 0, false
	}

	gid, err := strconv.Atoi(sudoGID)
	if err != nil || gid < 0 {
		return 0, 0, false
	}

	return uid, gid, true
}

func (s *HTTPServer) Start() error {
	if err := os.Remove(s.socketPath); err != nil && !os.IsNotExist(err) {
		return errors.New("failed to remove pre-existing socket path").Wrap(err)
	}

	s.logger.Debug("Booting up HTTP Server on UNIX socket", "socket.path", s.socketPath)
	listener, err := net.Listen("unix", s.socketPath)
	if err != nil {
		return errors.New("failed to start listening on socket path").Wrap(err)
	}

	s.logger.Info("HTTP Server Started on UNIX socket", "socket.path", s.socketPath)

	if uid, gid, ok := socketOwnerFromSudo(); ok {
		if err := os.Chown(s.socketPath, uid, gid); err != nil {
			listener.Close()
			return errors.New("failed to set socket owner").KV("uid", uid).KV("gid", gid).Wrap(err)
		}
	}

	if err := os.Chmod(s.socketPath, 0o600); err != nil {
		listener.Close()
		return errors.New("failed to change ownership for socket file").Wrap(err)
	}

	server := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 2 * time.Second,
	}

	s.server = server

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

func (s *HTTPServer) Stop(ctx context.Context) error {
	if s.server == nil {
		return errors.New("Stop(context.Context) method must be called after server start")
	}
	return s.server.Shutdown(ctx)
}

func NewHTTPServer(handler http.Handler) *HTTPServer {
	return &HTTPServer{
		logger:     fastlog.New().Console(),
		socketPath: config.ServerSocketPath,
		handler:    handler,
	}
}
