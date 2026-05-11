package gitshame

import (
	"errors"
	"os/exec"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
)

func copyToClipboard(text string) tea.Cmd {
	return func() tea.Msg {
		return copyMsg{text: text, err: writeClipboard(text)}
	}
}

func writeClipboard(text string) error {
	var errs []string
	if pbcopy, err := exec.LookPath("pbcopy"); err == nil {
		cmd := exec.Command(pbcopy)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		} else {
			errs = append(errs, "pbcopy: "+err.Error())
		}
	} else {
		errs = append(errs, "pbcopy: "+err.Error())
	}
	if err := clipboard.WriteAll(text); err == nil {
		return nil
	} else {
		errs = append(errs, "clipboard: "+err.Error())
	}
	return errors.New(strings.Join(errs, "; "))
}
