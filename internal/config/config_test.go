package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, dir string, name string, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfig_BasicMounts(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: test
    type: sshfs
    mount_dir_path: ~/mnt/test
    sshfs:
      host: example.com
      remote_path: /data
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 1 {
		t.Fatalf("expected 1 mount, got %d", len(cfg.Mounts))
	}
	if cfg.Mounts[0].Name != "test" {
		t.Errorf("expected name 'test', got '%s'", cfg.Mounts[0].Name)
	}
}

func TestLoadConfig_EmptyConfig(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `{}
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 0 {
		t.Errorf("expected 0 mounts, got %d", len(cfg.Mounts))
	}
	if cfg.Daemon == nil {
		t.Fatal("expected daemon defaults")
	}
	if cfg.Daemon.GetLogTarget() != "syslog" {
		t.Fatalf("expected default daemon log target syslog, got %q", cfg.Daemon.GetLogTarget())
	}
}

func TestLoadConfig_DaemonLogTargetSyslog(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
daemon:
  log_target: syslog
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Daemon.GetLogTarget() != "syslog" {
		t.Fatalf("expected daemon log target syslog, got %q", cfg.Daemon.GetLogTarget())
	}
}

func TestLoadConfig_DaemonLogTargetStderr(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
daemon:
  log_target: stderr
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Daemon.GetLogTarget() != "stderr" {
		t.Fatalf("expected daemon log target stderr, got %q", cfg.Daemon.GetLogTarget())
	}
}

func TestLoadConfig_NormalizesDaemonLogFile(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
daemon:
  log_file: ~/gomount-daemon-test.log
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Daemon.LogFile == "~/gomount-daemon-test.log" {
		t.Fatal("expected daemon log_file to be expanded")
	}
	if !filepath.IsAbs(cfg.Daemon.LogFile) {
		t.Fatalf("expected absolute daemon log_file, got %q", cfg.Daemon.LogFile)
	}
}

func TestLoadConfig_NormalizesDaemonSocketPath(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
daemon:
  socket_path: ~/gomount-test.sock
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Daemon.SocketPath == "~/gomount-test.sock" {
		t.Fatal("expected daemon socket_path to be expanded")
	}
	if !filepath.IsAbs(cfg.Daemon.SocketPath) {
		t.Fatalf("expected absolute daemon socket_path, got %q", cfg.Daemon.SocketPath)
	}
}

func TestLoadConfig_RejectsInvalidDaemonLogTarget(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
daemon:
  log_target: system
`)
	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected invalid daemon log target to fail")
	}
}

func TestLoadConfig_IncludeSingleFile(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "shared.yaml", `
mounts:
  - name: shared
    type: sshfs
    mount_dir_path: ~/mnt/shared
    sshfs:
      host: shared.example.com
      remote_path: /data
`)
	path := writeTestFile(t, dir, "config.yaml", `
include:
  - shared.yaml
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 1 {
		t.Fatalf("expected 1 mount, got %d", len(cfg.Mounts))
	}
	if cfg.Mounts[0].Name != "shared" {
		t.Errorf("expected name 'shared', got '%s'", cfg.Mounts[0].Name)
	}
}

func TestLoadConfig_IncludeWithLocalMounts(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "shared.yaml", `
mounts:
  - name: shared
    type: sshfs
    mount_dir_path: ~/mnt/shared
    sshfs:
      host: shared.example.com
      remote_path: /data
`)
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: local
    type: sshfs
    mount_dir_path: ~/mnt/local
    sshfs:
      host: local.example.com
      remote_path: /local

include:
  - shared.yaml
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 2 {
		t.Fatalf("expected 2 mounts, got %d", len(cfg.Mounts))
	}
	if cfg.Mounts[0].Name != "local" {
		t.Errorf("expected first mount 'local', got '%s'", cfg.Mounts[0].Name)
	}
	if cfg.Mounts[1].Name != "shared" {
		t.Errorf("expected second mount 'shared', got '%s'", cfg.Mounts[1].Name)
	}
}

func TestLoadConfig_IncludeGlob(t *testing.T) {
	dir := t.TempDir()
	subdir := filepath.Join(dir, "includes")
	os.MkdirAll(subdir, 0755)
	writeTestFile(t, subdir, "a.yaml", `
mounts:
  - name: alpha
    type: sshfs
    mount_dir_path: ~/mnt/a
    sshfs:
      host: a.example.com
      remote_path: /a
`)
	writeTestFile(t, subdir, "b.yaml", `
mounts:
  - name: beta
    type: sshfs
    mount_dir_path: ~/mnt/b
    sshfs:
      host: b.example.com
      remote_path: /b
`)
	path := writeTestFile(t, dir, "config.yaml", `
include:
  - "includes/*.yaml"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 2 {
		t.Fatalf("expected 2 mounts, got %d", len(cfg.Mounts))
	}
}

func TestLoadConfig_IncludeNotFoundWarning(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
include:
  - nonexistent.yaml
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 0 {
		t.Errorf("expected 0 mounts, got %d", len(cfg.Mounts))
	}
}

func TestLoadConfig_GlobNoMatchSilent(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
include:
  - "nomatch-*.yaml"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 0 {
		t.Errorf("expected 0 mounts, got %d", len(cfg.Mounts))
	}
}

func TestLoadConfig_CircularInclude(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "a.yaml", `
include:
  - b.yaml
mounts:
  - name: from-a
    type: sshfs
    mount_dir_path: ~/mnt/a
    sshfs:
      host: a.example.com
      remote_path: /a
`)
	writeTestFile(t, dir, "b.yaml", `
include:
  - a.yaml
mounts:
  - name: from-b
    type: sshfs
    mount_dir_path: ~/mnt/b
    sshfs:
      host: b.example.com
      remote_path: /b
`)
	cfg, err := LoadConfig(filepath.Join(dir, "a.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 2 {
		t.Fatalf("expected 2 mounts, got %d", len(cfg.Mounts))
	}
}

func TestLoadConfig_NameConflict(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "shared.yaml", `
mounts:
  - name: dup
    type: sshfs
    mount_dir_path: ~/mnt/shared
    sshfs:
      host: shared.example.com
      remote_path: /data
`)
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: dup
    type: sshfs
    mount_dir_path: ~/mnt/local
    sshfs:
      host: local.example.com
      remote_path: /local

include:
  - shared.yaml
`)
	_, err := LoadConfig(path)
	if err == nil {
		t.Fatal("expected error for name conflict")
	}
}

func TestLoadConfig_SortingByName(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: charlie
    type: sshfs
    mount_dir_path: ~/mnt/c
    sshfs:
      host: c.example.com
      remote_path: /c
  - name: alpha
    type: sshfs
    mount_dir_path: ~/mnt/a
    sshfs:
      host: a.example.com
      remote_path: /a
  - name: bravo
    type: sshfs
    mount_dir_path: ~/mnt/b
    sshfs:
      host: b.example.com
      remote_path: /b

sorting:
  by: name
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 3 {
		t.Fatalf("expected 3 mounts, got %d", len(cfg.Mounts))
	}
	names := []string{cfg.Mounts[0].Name, cfg.Mounts[1].Name, cfg.Mounts[2].Name}
	expected := []string{"alpha", "bravo", "charlie"}
	for i, n := range expected {
		if names[i] != n {
			t.Errorf("position %d: expected '%s', got '%s'", i, n, names[i])
		}
	}
}

func TestLoadConfig_SortingByNameDesc(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: alpha
    type: sshfs
    mount_dir_path: ~/mnt/a
    sshfs:
      host: a.example.com
      remote_path: /a
  - name: bravo
    type: sshfs
    mount_dir_path: ~/mnt/b
    sshfs:
      host: b.example.com
      remote_path: /b

sorting:
  by:
    - "-name"
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mounts[0].Name != "bravo" {
		t.Errorf("expected first 'bravo', got '%s'", cfg.Mounts[0].Name)
	}
	if cfg.Mounts[1].Name != "alpha" {
		t.Errorf("expected second 'alpha', got '%s'", cfg.Mounts[1].Name)
	}
}

func TestLoadConfig_IncludedFileSortingIgnored(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "shared.yaml", `
mounts:
  - name: z-shared
    type: sshfs
    mount_dir_path: ~/mnt/z
    sshfs:
      host: z.example.com
      remote_path: /z
  - name: a-shared
    type: sshfs
    mount_dir_path: ~/mnt/a
    sshfs:
      host: a.example.com
      remote_path: /a

sorting:
  by: name
`)
	path := writeTestFile(t, dir, "config.yaml", `
include:
  - shared.yaml
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mounts[0].Name != "z-shared" {
		t.Errorf("sorting from included file should be ignored; expected 'z-shared' first, got '%s'", cfg.Mounts[0].Name)
	}
}

func TestLoadConfig_NoSorting(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: zebra
    type: sshfs
    mount_dir_path: ~/mnt/z
    sshfs:
      host: z.example.com
      remote_path: /z
  - name: alpha
    type: sshfs
    mount_dir_path: ~/mnt/a
    sshfs:
      host: a.example.com
      remote_path: /a
`)
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mounts[0].Name != "zebra" || cfg.Mounts[1].Name != "alpha" {
		t.Errorf("expected declaration order preserved: zebra, alpha; got %s, %s", cfg.Mounts[0].Name, cfg.Mounts[1].Name)
	}
}

func TestLoadConfigWithReport_NoIncludes(t *testing.T) {
	dir := t.TempDir()
	path := writeTestFile(t, dir, "config.yaml", `
mounts:
  - name: local
    type: sshfs
    mount_dir_path: ~/mnt/local
    sshfs:
      host: local.example.com
      remote_path: /local
`)
	_, report, err := LoadConfigWithReport(path)
	if err != nil {
		t.Fatal(err)
	}
	if report == nil {
		t.Fatal("expected non-nil report")
	}
	if len(report.Includes) != 0 {
		t.Fatalf("expected 0 include events, got %d: %+v", len(report.Includes), report.Includes)
	}
}

func TestLoadConfigWithReport_RecursiveGlobMissingAndDuplicate(t *testing.T) {
	dir := t.TempDir()
	extraDir := filepath.Join(dir, "extra")
	if err := os.MkdirAll(extraDir, 0755); err != nil {
		t.Fatal(err)
	}

	teamPath := writeTestFile(t, dir, "team.yaml", `
mounts:
  - name: team-a
    type: sshfs
    mount_dir_path: ~/mnt/team-a
    sshfs:
      host: team-a.example.com
      remote_path: /a
  - name: team-b
    type: sshfs
    mount_dir_path: ~/mnt/team-b
    sshfs:
      host: team-b.example.com
      remote_path: /b
`)
	workPath := writeTestFile(t, dir, "work.yaml", `
include:
  - team.yaml
mounts:
  - name: work-a
    type: sshfs
    mount_dir_path: ~/mnt/work-a
    sshfs:
      host: work-a.example.com
      remote_path: /work
`)
	extraAPath := writeTestFile(t, extraDir, "a.yaml", `
mounts:
  - name: extra-a
    type: sshfs
    mount_dir_path: ~/mnt/extra-a
    sshfs:
      host: extra-a.example.com
      remote_path: /ea
`)
	extraBPath := writeTestFile(t, extraDir, "b.yaml", `
mounts:
  - name: extra-b
    type: sshfs
    mount_dir_path: ~/mnt/extra-b
    sshfs:
      host: extra-b.example.com
      remote_path: /eb
`)
	rootPath := writeTestFile(t, dir, "config.yaml", `
include:
  - work.yaml
  - "extra/*.yaml"
  - "nomatch/*.yaml"
  - missing.yaml
  - work.yaml
`)

	cfg, report, err := LoadConfigWithReport(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Mounts) != 5 {
		t.Fatalf("expected 5 mounts, got %d", len(cfg.Mounts))
	}
	if len(report.Includes) != 6 {
		t.Fatalf("expected 6 include events, got %d: %+v", len(report.Includes), report.Includes)
	}

	expected := []struct {
		path       string
		sourcePath string
		isDirect   bool
		status     IncludeStatus
		mountCount int
		reason     string
	}{
		{workPath, rootPath, true, IncludeStatusLoaded, 1, ""},
		{teamPath, workPath, false, IncludeStatusLoaded, 2, ""},
		{extraAPath, rootPath, true, IncludeStatusLoaded, 1, ""},
		{extraBPath, rootPath, true, IncludeStatusLoaded, 1, ""},
		{filepath.Join(dir, "missing.yaml"), rootPath, true, IncludeStatusNotFound, 0, "file not found"},
		{workPath, rootPath, true, IncludeStatusSkipped, 0, "already loaded"},
	}

	for i, want := range expected {
		got := report.Includes[i]
		if got.Path != want.path || got.SourcePath != want.sourcePath || got.IsDirect != want.isDirect ||
			got.Status != want.status || got.MountCount != want.mountCount || got.Reason != want.reason {
			t.Errorf("event[%d] = %+v, want %+v", i, got, want)
		}
	}
}

func TestLoadConfigWithReport_FailedIncludedFileRecorded(t *testing.T) {
	dir := t.TempDir()
	okPath := writeTestFile(t, dir, "ok.yaml", `
mounts:
  - name: ok
    type: sshfs
    mount_dir_path: ~/mnt/ok
    sshfs:
      host: ok.example.com
      remote_path: /ok
`)
	brokenPath := writeTestFile(t, dir, "broken.yaml", `
mounts:
  - name: broken
    type: sshfs
    mount_dir_path: ~/mnt/broken
`)
	rootPath := writeTestFile(t, dir, "config.yaml", `
include:
  - ok.yaml
  - broken.yaml
`)

	_, report, err := LoadConfigWithReport(rootPath)
	if err == nil {
		t.Fatal("expected error for broken included file")
	}
	if report == nil || len(report.Includes) != 2 {
		t.Fatalf("expected 2 include events in report, got %+v", report)
	}
	if report.Includes[0].Path != okPath || report.Includes[0].Status != IncludeStatusLoaded {
		t.Errorf("unexpected first event: %+v", report.Includes[0])
	}
	if report.Includes[1].Path != brokenPath || report.Includes[1].Status != IncludeStatusFailed || report.Includes[1].Err == nil {
		t.Errorf("unexpected second event: %+v", report.Includes[1])
	}
}
