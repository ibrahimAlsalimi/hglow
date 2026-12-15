package pager

import (
	"os"
	"os/exec"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"hglow/internal/sanitize"
)

// openURL starts the browser or mail program.
func openURL(url string) tea.Cmd {
	// The document tree only holds checked URLs. Checking again here keeps
	// this function safe whatever its caller does.
	url, ok := sanitize.URL(url)
	if !ok {
		return func() tea.Msg { return noteMsg("refused to open this link") }
	}
	return func() tea.Msg {
		// No shell is involved: the URL is a single argument.
		cmd := exec.Command("xdg-open", url)
		// A session of its own lets a newly started browser outlive us.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Run(); err != nil {
			return noteMsg("xdg-open: " + err.Error())
		}
		return noteMsg("")
	}
}

// copyToClipboard prefers the desktop's tools and falls back to asking the
// terminal, which also works over ssh.
func copyToClipboard(s string) tea.Cmd {
	for _, tool := range []struct {
		env  string
		argv []string
	}{
		{"WAYLAND_DISPLAY", []string{"wl-copy"}},
		{"DISPLAY", []string{"xclip", "-selection", "clipboard"}},
	} {
		path, err := exec.LookPath(tool.argv[0])
		if os.Getenv(tool.env) == "" || err != nil {
			continue
		}
		return func() tea.Msg {
			cmd := exec.Command(path, tool.argv[1:]...)
			cmd.Stdin = strings.NewReader(s)
			if err := cmd.Run(); err != nil {
				return noteMsg(tool.argv[0] + ": " + err.Error())
			}
			return noteMsg("URL copied")
		}
	}
	return tea.Sequence(tea.SetClipboard(s), func() tea.Msg { return noteMsg("URL sent to the terminal's clipboard") })
}
