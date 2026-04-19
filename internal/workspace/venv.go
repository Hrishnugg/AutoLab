package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type VenvRequest struct {
	UVBinary         string
	RequirementsPath string
}

func EnsureVenv(ctx context.Context, layout Layout, req VenvRequest) error {
	uvBinary := strings.TrimSpace(req.UVBinary)
	if uvBinary == "" {
		uvBinary = "uv"
	}

	if _, err := os.Stat(layout.Venv); err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("stat venv: %w", err)
		}
		cmd := exec.CommandContext(ctx, uvBinary, "venv", layout.Venv)
		cmd.Dir = layout.Root
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("uv venv: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}

	requirementsPath := strings.TrimSpace(req.RequirementsPath)
	if requirementsPath == "" {
		requirementsPath = layout.RequirementsFile
	}
	if _, err := os.Stat(requirementsPath); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat requirements file: %w", err)
	}

	pythonPath := venvPythonPath(layout.Venv)
	cmd := exec.CommandContext(ctx, uvBinary, "pip", "install", "--python", pythonPath, "-r", requirementsPath)
	cmd.Dir = layout.Root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("uv pip install: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func venvPythonPath(venvDir string) string {
	windowsPath := filepath.Join(venvDir, "Scripts", "python.exe")
	if _, err := os.Stat(windowsPath); err == nil {
		return windowsPath
	}
	return filepath.Join(venvDir, "bin", "python")
}
