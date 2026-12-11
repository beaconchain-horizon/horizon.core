package db

import (
	"path/filepath"
	"testing"
)

func TestSwitchDatabasePathUsesCanonicalHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HORIZON_HOME", home)
	got := SwitchDatabasePath("")
	want := filepath.Join(home, "data", "horizon-switch.db")
	if got != want {
		t.Fatalf("SwitchDatabasePath() = %q, want %q", got, want)
	}
}

func TestRelativeOverrideUsesCanonicalHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HORIZON_HOME", home)
	got := SwitchDatabasePath(filepath.Join("custom", "ledger.db"))
	want := filepath.Join(home, "custom", "ledger.db")
	if got != want {
		t.Fatalf("SwitchDatabasePath(relative) = %q, want %q", got, want)
	}
}

func TestAbsoluteOverrideIsPreserved(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HORIZON_HOME", home)
	absolute := filepath.Join(home, "external", "ledger.db")
	if got := SwitchDatabasePath(absolute); got != absolute {
		t.Fatalf("absolute path changed: got %q, want %q", got, absolute)
	}
}

func TestMemoryDSNIsPreserved(t *testing.T) {
	t.Setenv("HORIZON_HOME", t.TempDir())
	if got := SwitchDatabasePath(":memory:"); got != ":memory:" {
		t.Fatalf("memory DSN changed: %q", got)
	}
}

func TestAPIDatabasePreservesExistingRootLayout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HORIZON_HOME", home)
	got := APIDatabasePath("", "main")
	want := filepath.Join(home, "horizon-core-main.db")
	if got != want {
		t.Fatalf("APIDatabasePath() = %q, want %q", got, want)
	}
	if got == SwitchDatabasePath("") {
		t.Fatal("API database must not share the Switch ledger file")
	}
}

func TestAPIDatabaseHonorsExplicitRelativeOverride(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HORIZON_HOME", home)
	got := APIDatabasePath(filepath.Join("data", "api.db"), "main")
	want := filepath.Join(home, "data", "api.db")
	if got != want {
		t.Fatalf("APIDatabasePath(override) = %q, want %q", got, want)
	}
}
