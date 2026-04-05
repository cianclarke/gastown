package daemon

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/steveyegge/gastown/internal/constants"
	"github.com/steveyegge/gastown/internal/dog"
)

func TestWispReaperInterval(t *testing.T) {
	// Default (now 1h after Dog-driven refactor)
	if got := wispReaperInterval(nil); got != defaultWispReaperInterval {
		t.Errorf("expected default %v, got %v", defaultWispReaperInterval, got)
	}

	// Custom
	config := &DaemonPatrolConfig{
		Patrols: &PatrolsConfig{
			WispReaper: &WispReaperConfig{
				Enabled:     true,
				IntervalStr: "2h",
			},
		},
	}
	if got := wispReaperInterval(config); got != 2*time.Hour {
		t.Errorf("expected 2h, got %v", got)
	}

	// Invalid falls back to default
	config.Patrols.WispReaper.IntervalStr = "nope"
	if got := wispReaperInterval(config); got != defaultWispReaperInterval {
		t.Errorf("expected default for invalid, got %v", got)
	}
}

func TestWispReaperMaxAge(t *testing.T) {
	if got := wispReaperMaxAge(nil); got != defaultWispMaxAge {
		t.Errorf("expected default %v, got %v", defaultWispMaxAge, got)
	}

	config := &DaemonPatrolConfig{
		Patrols: &PatrolsConfig{
			WispReaper: &WispReaperConfig{
				Enabled:   true,
				MaxAgeStr: "48h",
			},
		},
	}
	if got := wispReaperMaxAge(config); got != 48*time.Hour {
		t.Errorf("expected 48h, got %v", got)
	}
}

func TestWispDeleteAge(t *testing.T) {
	if got := wispDeleteAge(nil); got != defaultWispDeleteAge {
		t.Errorf("expected default %v, got %v", defaultWispDeleteAge, got)
	}

	config := &DaemonPatrolConfig{
		Patrols: &PatrolsConfig{
			WispReaper: &WispReaperConfig{
				Enabled:      true,
				DeleteAgeStr: "336h",
			},
		},
	}
	if got := wispDeleteAge(config); got != 14*24*time.Hour {
		t.Errorf("expected 336h, got %v", got)
	}
}

func TestDefaultReaperIntervalIsOneHour(t *testing.T) {
	// Verify the default changed from 30m to 1h per issue gt-caf7.
	if defaultWispReaperInterval != 1*time.Hour {
		t.Errorf("expected default interval 1h, got %v", defaultWispReaperInterval)
	}
}

func TestShouldDispatchReaperDogSkipsActiveDog(t *testing.T) {
	townRoot := t.TempDir()
	writeDogState(t, townRoot, "alpha", &dog.DogState{
		Name:          "alpha",
		State:         dog.StateWorking,
		Work:          constants.MolDogReaper,
		WorkStartedAt: time.Now().Add(-2 * time.Minute),
		LastActive:    time.Now(),
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	})

	d := testDaemonForReaper(townRoot)
	ok, reason := d.shouldDispatchReaperDog(time.Now(), time.Hour)
	if ok {
		t.Fatal("expected active reaper dog to block dispatch")
	}
	if reason == "" {
		t.Fatal("expected skip reason for active reaper dog")
	}
}

func TestShouldDispatchReaperDogSkipsRecentDispatch(t *testing.T) {
	townRoot := t.TempDir()
	d := testDaemonForReaper(townRoot)
	if err := d.recordWispReaperDispatch(time.Now().Add(-10 * time.Minute)); err != nil {
		t.Fatalf("recordWispReaperDispatch() error = %v", err)
	}

	ok, reason := d.shouldDispatchReaperDog(time.Now(), time.Hour)
	if ok {
		t.Fatal("expected recent reaper dispatch to block dispatch")
	}
	if reason == "" {
		t.Fatal("expected skip reason for recent reaper dispatch")
	}
}

func TestShouldDispatchReaperDogAllowsStaleDispatch(t *testing.T) {
	townRoot := t.TempDir()
	d := testDaemonForReaper(townRoot)
	if err := d.recordWispReaperDispatch(time.Now().Add(-2 * time.Hour)); err != nil {
		t.Fatalf("recordWispReaperDispatch() error = %v", err)
	}

	ok, reason := d.shouldDispatchReaperDog(time.Now(), time.Hour)
	if !ok {
		t.Fatalf("expected stale reaper dispatch to allow dispatch, reason=%q", reason)
	}
}

func testDaemonForReaper(townRoot string) *Daemon {
	return &Daemon{
		config: &Config{TownRoot: townRoot},
		logger: log.New(io.Discard, "", 0),
	}
}

func writeDogState(t *testing.T, townRoot, name string, state *dog.DogState) {
	t.Helper()
	dogDir := filepath.Join(townRoot, "deacon", "dogs", name)
	if err := os.MkdirAll(dogDir, 0755); err != nil {
		t.Fatalf("MkdirAll(%s) error = %v", dogDir, err)
	}
	if err := os.WriteFile(filepath.Join(dogDir, ".dog.json"), []byte(`{
  "name": "`+state.Name+`",
  "state": "`+string(state.State)+`",
  "last_active": "`+state.LastActive.Format(time.RFC3339Nano)+`",
  "work": "`+state.Work+`",
  "work_started_at": "`+state.WorkStartedAt.Format(time.RFC3339Nano)+`",
  "created_at": "`+state.CreatedAt.Format(time.RFC3339Nano)+`",
  "updated_at": "`+state.UpdatedAt.Format(time.RFC3339Nano)+`"
}`), 0644); err != nil {
		t.Fatalf("WriteFile(.dog.json) error = %v", err)
	}
}
