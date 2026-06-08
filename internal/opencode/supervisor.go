package opencode

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	Binary       string
	Host         string
	Port         int
	Username     string
	Password     string
	ExtraArgs    []string
	ReadyTimeout time.Duration
}

type Supervisor struct {
	logger *slog.Logger
	cfg    Config

	mu      sync.Mutex
	cmd     *exec.Cmd
	port    int
	running bool
	stopped chan struct{}
}

func NewSupervisor(logger *slog.Logger, cfg Config) *Supervisor {
	if logger == nil {
		logger = slog.Default()
	}
	if strings.TrimSpace(cfg.Binary) == "" {
		cfg.Binary = "opencode"
	}
	if strings.TrimSpace(cfg.Host) == "" {
		cfg.Host = "127.0.0.1"
	}
	if strings.TrimSpace(cfg.Username) == "" {
		cfg.Username = "autolab"
	}
	if cfg.ReadyTimeout <= 0 {
		cfg.ReadyTimeout = 30 * time.Second
	}
	return &Supervisor{
		logger:  logger,
		cfg:     cfg,
		stopped: make(chan struct{}),
	}
}

func (s *Supervisor) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return nil
	}

	port := s.cfg.Port
	if port == 0 {
		var err error
		port, err = pickPort()
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("pick opencode port: %w", err)
		}
	}

	args := []string{
		"serve",
		"--hostname", s.cfg.Host,
		"--port", strconv.Itoa(port),
	}
	args = append(args, s.cfg.ExtraArgs...)

	cmd := exec.Command(s.cfg.Binary, args...)
	cmd.Env = append(os.Environ(),
		"OPENCODE_SERVER_USERNAME="+s.cfg.Username,
		"OPENCODE_SERVER_PASSWORD="+s.cfg.Password,
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("opencode stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("opencode stderr pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("start opencode: %w", err)
	}

	s.cmd = cmd
	s.port = port
	s.running = true
	s.stopped = make(chan struct{})
	s.mu.Unlock()

	go s.pipeToLog(stdout, "stdout")
	go s.pipeToLog(stderr, "stderr")
	go s.waitProcess(cmd)

	if err := s.waitReady(ctx); err != nil {
		_ = s.Stop()
		return err
	}
	return nil
}

func (s *Supervisor) Stop() error {
	s.mu.Lock()
	cmd := s.cmd
	stopped := s.stopped
	running := s.running
	s.mu.Unlock()

	if !running || cmd == nil || cmd.Process == nil {
		return nil
	}

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil && err != os.ErrProcessDone {
		return fmt.Errorf("sigterm opencode: %w", err)
	}

	select {
	case <-stopped:
		return nil
	case <-time.After(5 * time.Second):
		if err := cmd.Process.Kill(); err != nil && err != os.ErrProcessDone {
			return fmt.Errorf("kill opencode: %w", err)
		}
		<-stopped
		return nil
	}
}

func (s *Supervisor) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Supervisor) BaseURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("http://%s:%d", s.cfg.Host, s.port)
}

func (s *Supervisor) BasicAuth() (string, string) {
	return s.cfg.Username, s.cfg.Password
}

func (s *Supervisor) waitReady(ctx context.Context) error {
	deadline := time.Now().Add(s.cfg.ReadyTimeout)
	for {
		if !s.IsRunning() {
			return fmt.Errorf("opencode exited during startup")
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.port)), 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("opencode did not become ready within %s", s.cfg.ReadyTimeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (s *Supervisor) waitProcess(cmd *exec.Cmd) {
	if err := cmd.Wait(); err != nil && s.logger != nil {
		s.logger.Warn("opencode exited", "error", err)
	}

	s.mu.Lock()
	if s.cmd == cmd {
		s.running = false
		close(s.stopped)
	}
	s.mu.Unlock()
}

func (s *Supervisor) pipeToLog(reader io.ReadCloser, stream string) {
	defer reader.Close()

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		s.logger.Debug("opencode", "stream", stream, "line", line)
	}
}

func pickPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}
