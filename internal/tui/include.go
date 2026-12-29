package tui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/hsldymq/gomount/internal/config"
)

// PrintIncludeReport 将配置 include 载入报告输出到指定 writer
func PrintIncludeReport(w io.Writer, report *config.LoadReport) {
	if w == nil || report == nil || len(report.Includes) == 0 {
		return
	}
	fmt.Fprint(w, FormatIncludeReport(w, report))
}

// FormatIncludeReport 以扁平格式渲染配置 include 载入报告
func FormatIncludeReport(w io.Writer, report *config.LoadReport) string {
	home, _ := os.UserHomeDir()
	return formatIncludeReportWithHome(w, report, home)
}

func formatIncludeReportWithHome(w io.Writer, report *config.LoadReport, home string) string {
	if report == nil || len(report.Includes) == 0 {
		return ""
	}

	renderer := lipgloss.NewRenderer(w)
	loadedStyle := renderer.NewStyle().Foreground(successColor)
	warnStyle := renderer.NewStyle().Foreground(warningColor)
	skipStyle := renderer.NewStyle().Foreground(dimColor)
	failStyle := renderer.NewStyle().Foreground(errorColor).Bold(true)
	sourceStyle := renderer.NewStyle().Foreground(subtleColor)

	var b strings.Builder
	b.WriteString("Included configs:\n")

	for _, ev := range report.Includes {
		pathText := shortenHomePath(ev.Path, home)
		if !ev.IsDirect && ev.SourcePath != "" {
			fromText := sourceStyle.Render(fmt.Sprintf("(from %s)", shortenHomePath(ev.SourcePath, home)))
			fmt.Fprintf(&b, "  %s %s\n", pathText, fromText)
		} else {
			fmt.Fprintf(&b, "  %s\n", pathText)
		}

		var statusText string
		switch ev.Status {
		case config.IncludeStatusLoaded:
			statusText = loadedStyle.Render(fmt.Sprintf("✓ Loaded (%s)", formatMountCount(ev.MountCount)))
		case config.IncludeStatusNotFound:
			reason := ev.Reason
			if reason == "" {
				reason = "file not found"
			}
			statusText = warnStyle.Render(fmt.Sprintf("! Warning: %s", reason))
		case config.IncludeStatusSkipped:
			reason := ev.Reason
			if reason == "" {
				reason = "already loaded"
			}
			statusText = skipStyle.Render(fmt.Sprintf("- Skipped: %s", reason))
		case config.IncludeStatusFailed:
			errMsg := ev.Reason
			if ev.Err != nil {
				errMsg = firstLine(ev.Err.Error())
			}
			if errMsg == "" {
				errMsg = "failed to load"
			}
			statusText = failStyle.Render(fmt.Sprintf("✗ Failed: %s", errMsg))
		}

		fmt.Fprintf(&b, "    %s\n", statusText)
	}

	b.WriteString("\n")
	return b.String()
}

func formatMountCount(n int) string {
	if n == 1 {
		return "1 mount"
	}
	return fmt.Sprintf("%d mounts", n)
}

func shortenHomePath(path, home string) string {
	if home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	prefix := home + string(os.PathSeparator)
	if strings.HasPrefix(path, prefix) {
		return "~" + path[len(home):]
	}
	return path
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx != -1 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}
