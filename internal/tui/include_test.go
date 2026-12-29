package tui

import (
	"bytes"
	"errors"
	"testing"

	"github.com/hsldymq/gomount/internal/config"
)

func TestFormatIncludeReport_FlatOutput(t *testing.T) {
	report := &config.LoadReport{
		RootPath: "/home/alice/.config/gomount.yaml",
		Includes: []config.IncludeEvent{
			{
				Path:       "/home/alice/.config/gomount.d/work.yaml",
				SourcePath: "/home/alice/.config/gomount.yaml",
				IsDirect:   true,
				Status:     config.IncludeStatusLoaded,
				MountCount: 3,
			},
			{
				Path:       "/home/alice/.config/gomount.d/team.yaml",
				SourcePath: "/home/alice/.config/gomount.d/work.yaml",
				IsDirect:   false,
				Status:     config.IncludeStatusLoaded,
				MountCount: 1,
			},
			{
				Path:       "/home/alice2/other.yaml",
				SourcePath: "/home/alice/.config/gomount.yaml",
				IsDirect:   true,
				Status:     config.IncludeStatusNotFound,
				Reason:     "file not found",
			},
			{
				Path:       "/home/alice/.config/gomount.d/work.yaml",
				SourcePath: "/home/alice/.config/gomount.d/team.yaml",
				IsDirect:   false,
				Status:     config.IncludeStatusSkipped,
				Reason:     "already loaded",
			},
			{
				Path:       "/home/alice/.config/gomount.d/broken.yaml",
				SourcePath: "/home/alice/.config/gomount.yaml",
				IsDirect:   true,
				Status:     config.IncludeStatusFailed,
				Err:        errors.New("failed to parse config: yaml error\ndetail line"),
			},
		},
	}

	var buf bytes.Buffer
	got := formatIncludeReportWithHome(&buf, report, "/home/alice")
	want := "Included configs:\n" +
		"  ~/.config/gomount.d/work.yaml\n" +
		"    ✓ Loaded (3 mounts)\n" +
		"  ~/.config/gomount.d/team.yaml (from ~/.config/gomount.d/work.yaml)\n" +
		"    ✓ Loaded (1 mount)\n" +
		"  /home/alice2/other.yaml\n" +
		"    ! Warning: file not found\n" +
		"  ~/.config/gomount.d/work.yaml (from ~/.config/gomount.d/team.yaml)\n" +
		"    - Skipped: already loaded\n" +
		"  ~/.config/gomount.d/broken.yaml\n" +
		"    ✗ Failed: failed to parse config: yaml error\n" +
		"\n"

	if got != want {
		t.Fatalf("formatIncludeReportWithHome() mismatch:\n--- got ---\n%s--- want ---\n%s", got, want)
	}
}

func TestPrintIncludeReport_EmptyIsSilent(t *testing.T) {
	var buf bytes.Buffer
	PrintIncludeReport(&buf, nil)
	PrintIncludeReport(&buf, &config.LoadReport{RootPath: "/tmp/config.yaml"})
	if buf.Len() != 0 {
		t.Fatalf("expected empty output, got %q", buf.String())
	}
}
