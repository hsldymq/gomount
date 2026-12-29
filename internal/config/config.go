package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/go-playground/validator/v10"
	"go.yaml.in/yaml/v3"
)

var validate *validator.Validate

func init() {
	validate = validator.New()
}

// DefaultConfigPath 返回默认配置文件路径
func DefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "gomount.yaml")
}

// IncludeStatus 表示单个 include 项的载入状态
type IncludeStatus string

const (
	IncludeStatusLoaded   IncludeStatus = "loaded"
	IncludeStatusNotFound IncludeStatus = "not_found"
	IncludeStatusSkipped  IncludeStatus = "skipped"
	IncludeStatusFailed   IncludeStatus = "failed"
)

// IncludeEvent 记录单个 include 文件的载入结果
type IncludeEvent struct {
	Path       string
	SourcePath string
	IsDirect   bool
	Status     IncludeStatus
	MountCount int
	Reason     string
	Err        error
}

// LoadReport 记录配置载入过程中的 include 轨迹
type LoadReport struct {
	RootPath string
	Includes []IncludeEvent
}

// LoadConfig 从指定路径或默认路径载入配置
func LoadConfig(path string) (*Config, error) {
	cfg, _, err := LoadConfigWithReport(path)
	return cfg, err
}

// LoadConfigWithReport 从指定路径或默认路径载入配置并返回 include 载入报告
func LoadConfigWithReport(path string) (*Config, *LoadReport, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	return doLoad(path)
}

func doLoad(path string) (*Config, *LoadReport, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, &ConfigError{Path: path, Err: fmt.Errorf("failed to resolve absolute path: %w", err)}
	}

	report := &LoadReport{RootPath: absPath}
	cfg, err := loadRecursive(absPath, "", 0, make(map[string]bool), report)
	if err != nil {
		return nil, report, err
	}

	if cfg.Sorting != nil && len(cfg.Sorting.By) > 0 {
		cfg.applySorting(cfg.Sorting)
	}

	if cfg.Daemon == nil {
		cfg.Daemon = &DaemonConfig{}
	}
	if err := cfg.Daemon.Validate(); err != nil {
		return nil, report, &ConfigError{Path: absPath, Err: err}
	}

	if err := cfg.Normalize(); err != nil {
		return nil, report, &ConfigError{Path: absPath, Err: fmt.Errorf("failed to normalize config: %w", err)}
	}

	return cfg, report, nil
}

func (d *DaemonConfig) Validate() error {
	switch d.GetLogTarget() {
	case "file", "stderr", "syslog":
		return nil
	default:
		return fmt.Errorf("daemon.log_target must be 'syslog', 'file', or 'stderr'")
	}
}

func loadRecursive(path string, sourcePath string, depth int, visited map[string]bool, report *LoadReport) (*Config, error) {
	var err error
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, &ConfigError{Path: path, Err: fmt.Errorf("failed to resolve absolute path: %w", err)}
	}

	recordFailed := func(err error) {
		if depth > 0 && report != nil {
			report.Includes = append(report.Includes, IncludeEvent{
				Path:       path,
				SourcePath: sourcePath,
				IsDirect:   depth == 1,
				Status:     IncludeStatusFailed,
				Err:        err,
			})
		}
	}

	if visited[path] {
		if depth > 0 && report != nil {
			report.Includes = append(report.Includes, IncludeEvent{
				Path:       path,
				SourcePath: sourcePath,
				IsDirect:   depth == 1,
				Status:     IncludeStatusSkipped,
				Reason:     "already loaded",
			})
		}
		return &Config{}, nil
	}
	visited[path] = true

	if _, err := os.Stat(path); os.IsNotExist(err) {
		notFoundErr := fmt.Errorf("config file not found")
		recordFailed(notFoundErr)
		return nil, &ConfigError{Path: path, Err: notFoundErr}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		readErr := fmt.Errorf("failed to read config: %w", err)
		recordFailed(readErr)
		return nil, &ConfigError{Path: path, Err: readErr}
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		parseErr := fmt.Errorf("failed to parse config: %w", err)
		recordFailed(parseErr)
		return nil, &ConfigError{Path: path, Err: parseErr}
	}

	for i := range cfg.Mounts {
		if err := validate.Struct(cfg.Mounts[i]); err != nil {
			valErr := fmt.Errorf("mount entry validation failed: %w", err)
			recordFailed(valErr)
			return nil, &ConfigError{Path: path, Err: valErr}
		}
		if err := cfg.Mounts[i].ValidateDriverConfig(); err != nil {
			recordFailed(err)
			return nil, &ConfigError{Path: path, Err: err}
		}
	}

	if err := cfg.checkNameConflicts(); err != nil {
		recordFailed(err)
		return nil, &ConfigError{Path: path, Err: err}
	}

	if depth > 0 && report != nil {
		report.Includes = append(report.Includes, IncludeEvent{
			Path:       path,
			SourcePath: sourcePath,
			IsDirect:   depth == 1,
			Status:     IncludeStatusLoaded,
			MountCount: len(cfg.Mounts),
		})
	}

	for _, includePattern := range cfg.Include {
		files, missingPath := resolveIncludePaths(includePattern, filepath.Dir(path))
		if missingPath != "" && report != nil {
			report.Includes = append(report.Includes, IncludeEvent{
				Path:       missingPath,
				SourcePath: path,
				IsDirect:   depth == 0,
				Status:     IncludeStatusNotFound,
				Reason:     "file not found",
			})
		}
		for _, file := range files {
			included, err := loadRecursive(file, path, depth+1, visited, report)
			if err != nil {
				return nil, err
			}
			cfg.Mounts = append(cfg.Mounts, included.Mounts...)
		}
	}

	cfg.Include = nil

	if err := cfg.checkNameConflicts(); err != nil {
		return nil, &ConfigError{Path: path, Err: err}
	}

	return cfg, nil
}

func resolveIncludePaths(pattern string, baseDir string) ([]string, string) {
	expanded := pattern
	if len(expanded) > 0 && expanded[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, ""
		}
		expanded = home + expanded[1:]
	}

	if !filepath.IsAbs(expanded) {
		expanded = filepath.Join(baseDir, expanded)
	}
	if absExpanded, err := filepath.Abs(expanded); err == nil {
		expanded = absExpanded
	}

	matches, err := filepath.Glob(expanded)
	if err != nil {
		return nil, ""
	}

	if len(matches) == 0 {
		if containsGlobChars(expanded) {
			return nil, ""
		}
		return nil, expanded
	}

	return matches, ""
}

func containsGlobChars(path string) bool {
	for i := 0; i < len(path); i++ {
		switch path[i] {
		case '*', '[', '?':
			return true
		}
	}
	return false
}

func (c *Config) checkNameConflicts() error {
	seen := make(map[string]bool)
	for _, m := range c.Mounts {
		if seen[m.Name] {
			return fmt.Errorf("duplicate mount entry name: '%s'", m.Name)
		}
		seen[m.Name] = true
	}
	return nil
}

func (c *Config) applySorting(s *SortingConfig) {
	if len(s.By) == 0 {
		return
	}

	sort.SliceStable(c.Mounts, func(i, j int) bool {
		for _, field := range s.By {
			desc := false
			f := field
			if len(f) > 0 && f[0] == '-' {
				desc = true
				f = f[1:]
			}
			cmp := compareField(c.Mounts[i], c.Mounts[j], f)
			if cmp == 0 {
				continue
			}
			if desc {
				return cmp > 0
			}
			return cmp < 0
		}
		return false
	})
}

func compareField(a, b MountEntry, field string) int {
	switch field {
	case "name":
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return 0
	default:
		return 0
	}
}

// Normalize 应用默认值并解析路径
func (c *Config) Normalize() error {
	if c.Daemon != nil {
		if err := c.Daemon.Normalize(); err != nil {
			return err
		}
	}
	for i := range c.Mounts {
		if err := c.Mounts[i].Normalize(); err != nil {
			return err
		}
	}
	return nil
}

func (d *DaemonConfig) Normalize() error {
	if d.LogFile != "" {
		logFile, err := normalizeUserPath(d.LogFile)
		if err != nil {
			return fmt.Errorf("failed to normalize daemon.log_file: %w", err)
		}
		d.LogFile = logFile
	}
	if d.SocketPath != "" {
		socketPath, err := normalizeUserPath(d.SocketPath)
		if err != nil {
			return fmt.Errorf("failed to normalize daemon.socket_path: %w", err)
		}
		d.SocketPath = socketPath
	}
	return nil
}

func normalizeUserPath(path string) (string, error) {
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to expand ~: %w", err)
		}
		path = home + path[1:]
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve absolute path: %w", err)
	}
	return absPath, nil
}

// Normalize 解析单个条目的挂载路径
func (m *MountEntry) Normalize() error {
	mountPath := m.MountDirPath

	if len(mountPath) > 0 && mountPath[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("failed to expand ~ in mount_dir_path for %s: %w", m.Name, err)
		}
		mountPath = home + mountPath[1:]
	}

	var err error
	mountPath, err = filepath.Abs(mountPath)
	if err != nil {
		return fmt.Errorf("failed to resolve absolute path for mount_dir_path of %s: %w", m.Name, err)
	}

	m.MountDirPath = mountPath
	return nil
}

// EnsureMountDir 如果挂载目录的父目录不存在则创建
func (m *MountEntry) EnsureMountDir() error {
	parentDir := filepath.Dir(m.MountDirPath)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return fmt.Errorf("failed to create parent directory for %s: %w", m.Name, err)
	}
	return nil
}

// FindByName 按名称查找挂载条目
func (c *Config) FindByName(name string) (*MountEntry, bool) {
	for i := range c.Mounts {
		if c.Mounts[i].Name == name {
			return &c.Mounts[i], true
		}
	}
	return nil, false
}

// GetMountEntryNames 返回所有挂载条目名称
func (c *Config) GetMountEntryNames() []string {
	names := make([]string, len(c.Mounts))
	for i, m := range c.Mounts {
		names[i] = m.Name
	}
	return names
}

// SetMountStatus 更新条目的挂载状态
func (c *Config) SetMountStatus(name string, isMounted bool) {
	for i := range c.Mounts {
		if c.Mounts[i].Name == name {
			c.Mounts[i].IsMounted = isMounted
			break
		}
	}
}

// CheckConfigPermissions 检查配置文件是否具有安全权限
func CheckConfigPermissions(path string) ([]string, []error) {
	var warnings []string
	var errors []error

	info, err := os.Stat(path)
	if err != nil {
		errors = append(errors, fmt.Errorf("failed to stat config file: %w", err))
		return warnings, errors
	}

	mode := info.Mode()

	if mode.Perm()&0004 != 0 {
		warnings = append(warnings, "Config file is world-readable. Consider chmod 600 for better security.")
	}

	if mode.Perm()&0040 != 0 {
		warnings = append(warnings, "Config file is group-readable. For best security, only the owner should read it.")
	}

	return warnings, errors
}

// ConfigError 配置加载或验证错误
type ConfigError struct {
	Path string
	Err  error
}

func (e *ConfigError) Error() string {
	return fmt.Sprintf("config error (%s): %s", e.Path, e.Err)
}

func (e *ConfigError) Unwrap() error {
	return e.Err
}
