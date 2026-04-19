// Package workspace materializes per-experiment Engineer v2 workspaces on disk.
// Each experiment gets a stable directory under the configured research root
// with its own git repository, uv-managed venv, AGENTS.md, and persisted
// context files.
package workspace
