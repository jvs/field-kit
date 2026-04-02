package todo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jvs/field-kit/internal/config"
	"github.com/jvs/field-kit/internal/flush"
	"github.com/jvs/field-kit/internal/gitutil"
	"github.com/jvs/field-kit/internal/tmux"
)

func Open(cfg config.Config, args []string) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}

	stagePath := filepath.Join(dataDir, "todo", "stage.md")
	listPath := filepath.Join(dataDir, "todo", "list.md")

	forceStage := contains(args, "--stage")
	forceList := contains(args, "--list")

	// Auto-flush if stage.md is non-empty and older than the timeout.
	// Skip if the user explicitly asked for a specific file.
	if !forceStage && !forceList {
		timeout := time.Duration(cfg.TodoFlushTimeout) * time.Minute
		old, err := flush.FileOlderThan(stagePath, timeout)
		if err == nil && old {
			stageData, err := os.ReadFile(stagePath)
			if err == nil && len(strings.TrimSpace(string(stageData))) > 0 {
				if err := doFlush(dataDir, stagePath, listPath, cfg.CommitInterval); err != nil {
					return fmt.Errorf("auto-flush: %w", err)
				}
				forceList = true // stage is now empty, open the list
			}
		}
	}

	// Decide which file to open.
	// --stage: always stage. --list: always list. Default: stage if non-empty, else list.
	var target string
	switch {
	case forceStage:
		target = stagePath
	case forceList:
		target = listPath
	default:
		info, err := os.Stat(stagePath)
		if err == nil && info.Size() > 0 {
			target = stagePath
		} else {
			target = listPath
		}
	}

	paneFile := filepath.Join(dataDir, "todo", "stage.pane")
	if err := tmux.OpenPopupTracked(tmux.EditorCmd(cfg.Editor, target), paneFile); err != nil {
		return err
	}

	return gitutil.MaybeCommit(dataDir, "auto: todo", false, cfg.CommitInterval)
}

func Flush(cfg config.Config) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}
	stagePath := filepath.Join(dataDir, "todo", "stage.md")
	listPath := filepath.Join(dataDir, "todo", "list.md")
	return doFlush(dataDir, stagePath, listPath, cfg.CommitInterval)
}

func doFlush(dataDir, stagePath, listPath string, commitInterval int) error {
	// Kill any open todo popup before reading stage, so we get the last saved state.
	paneFile := filepath.Join(dataDir, "todo", "stage.pane")
	if err := tmux.KillTrackedPopup(paneFile); err != nil {
		return fmt.Errorf("killing todo popup: %w", err)
	}

	stageData, err := os.ReadFile(stagePath)
	if err != nil {
		return fmt.Errorf("reading stage.md: %w", err)
	}
	if len(strings.TrimSpace(string(stageData))) == 0 {
		return nil // nothing to flush
	}

	listData, err := os.ReadFile(listPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading list.md: %w", err)
	}

	// Prepend stage to list, with a trailing newline separator if list is non-empty
	combined := stageData
	if len(listData) > 0 {
		if !strings.HasSuffix(string(stageData), "\n") {
			combined = append(combined, '\n')
		}
		combined = append(combined, listData...)
	}

	if err := os.WriteFile(listPath, combined, 0644); err != nil {
		return fmt.Errorf("writing list.md: %w", err)
	}
	if err := os.WriteFile(stagePath, []byte{}, 0644); err != nil {
		return fmt.Errorf("clearing stage.md: %w", err)
	}

	return gitutil.MaybeCommit(dataDir, "flush: todo", true, commitInterval)
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
