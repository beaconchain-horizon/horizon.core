package db

import (
	"os"
	"path/filepath"
	"strings"
)

// HorizonHome returns the single canonical runtime root. HORIZON_HOME wins;
// otherwise the repository root is found by locating go.mod and GENESIS.json.
func HorizonHome() string {
	if configured := strings.TrimSpace(os.Getenv("HORIZON_HOME")); configured != "" {
		absolute, err := filepath.Abs(configured)
		if err == nil {
			return filepath.Clean(absolute)
		}
		return filepath.Clean(configured)
	}
	if cwd, err := os.Getwd(); err == nil {
		if root := findHorizonRoot(cwd); root != "" {
			return root
		}
	}
	if exe, err := os.Executable(); err == nil {
		if root := findHorizonRoot(filepath.Dir(exe)); root != "" {
			return root
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		absolute, err := filepath.Abs(cwd)
		if err == nil {
			return filepath.Clean(absolute)
		}
	}
	return "."
}

func findHorizonRoot(start string) string {
	absolute, err := filepath.Abs(start)
	if err != nil {
		return ""
	}
	for current := filepath.Clean(absolute); ; current = filepath.Dir(current) {
		if isRegularFile(filepath.Join(current, "go.mod")) && isRegularFile(filepath.Join(current, "GENESIS.json")) {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return ""
		}
	}
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ResolveDatabasePath resolves relative paths under HORIZON_HOME. SQLite
// in-memory and URI DSNs remain unchanged; absolute paths remain absolute.
func ResolveDatabasePath(configured, defaultRelative string) string {
	value := strings.TrimSpace(configured)
	if value == "" {
		value = defaultRelative
	}
	if value == ":memory:" || strings.HasPrefix(strings.ToLower(value), "file:") {
		return value
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Clean(filepath.Join(HorizonHome(), value))
}

// SwitchDatabasePath is the canonical path for Switch and ledger utilities.
func SwitchDatabasePath(configured string) string {
	return ResolveDatabasePath(configured, filepath.Join("data", "horizon-switch.db"))
}

// APIDatabasePath intentionally preserves the existing root-level API database
// for the main node. It must not silently create data/horizon-core-main.db,
// which would be a second, empty database beside the user's existing ledger.
func APIDatabasePath(configured, nodeID string) string {
	if strings.TrimSpace(configured) != "" {
		return ResolveDatabasePath(configured, "")
	}
	if strings.TrimSpace(nodeID) == "" {
		nodeID = "main"
	}
	name := "horizon-core-" + nodeID + ".db"
	return ResolveDatabasePath(name, "")
}
