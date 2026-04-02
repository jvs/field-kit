package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jvs/field-kit/internal/calc"
	"github.com/jvs/field-kit/internal/config"
	"github.com/jvs/field-kit/internal/gitutil"
	"github.com/jvs/field-kit/internal/junk"
	"github.com/jvs/field-kit/internal/notes"
	"github.com/jvs/field-kit/internal/todo"
	"github.com/jvs/field-kit/internal/tmux"
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:   "kit",
	Short: "Field Kit — everyday-carry terminal tools",
}

func init() {
	rootCmd.AddCommand(
		initCmd,
		setupCmd,
		openCmd,
		toggleCmd,
		flushCmd,
		flushReopenCmd,
		statusCmd,
		installCmd,
		uninstallCmd,
		tmuxConfCmd,
	)
}

func loadConfig() (config.Config, error) {
	return config.Load("")
}

// prompt prints a prompt with a default value and reads a line from stdin.
// Returns the default if the user enters nothing.
func prompt(label, defaultVal string) (string, error) {
	fmt.Printf("%s [%s]: ", label, defaultVal)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return defaultVal, nil
	}
	return line, nil
}

// promptYN prints a yes/no prompt. defaultYes controls the default.
func promptYN(label string, defaultYes bool) (bool, error) {
	hint := "Y/n"
	if !defaultYes {
		hint = "y/N"
	}
	fmt.Printf("%s [%s]: ", label, hint)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return false, err
	}
	line = strings.TrimSpace(strings.ToLower(line))
	if line == "" {
		return defaultYes, nil
	}
	return line == "y" || line == "yes", nil
}

// --- kit init ---

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create ~/kit, git init, scaffold directories",
	RunE:  runInit,
}

func runInit(cmd *cobra.Command, args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}

	dirs := []string{
		filepath.Join(dataDir, "todo"),
		filepath.Join(dataDir, "notes", "today"),
		filepath.Join(dataDir, "notes", "topics"),
		filepath.Join(dataDir, "junk"),
		filepath.Join(dataDir, "calc", "history"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return fmt.Errorf("creating %s: %w", d, err)
		}
	}

	emptyFiles := []string{
		filepath.Join(dataDir, "todo", "stage.md"),
		filepath.Join(dataDir, "todo", "list.md"),
		filepath.Join(dataDir, "calc", "stage.md"),
	}
	for _, f := range emptyFiles {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			if err := os.WriteFile(f, []byte{}, 0644); err != nil {
				return fmt.Errorf("creating %s: %w", f, err)
			}
		}
	}

	if err := gitutil.Init(dataDir); err != nil {
		return err
	}

	fmt.Printf("Initialized kit data directory at %s\n", dataDir)
	return nil
}

// --- kit setup ---

var setupNonInteractive bool

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Interactive setup wizard",
	RunE:  runSetup,
}

func init() {
	setupCmd.Flags().BoolVar(&setupNonInteractive, "non-interactive", false, "Regenerate keybindings from existing config without prompting")
}

func runSetup(cmd *cobra.Command, args []string) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	if !setupNonInteractive {
		cfg.Editor, err = prompt("Editor", cfg.Editor)
		if err != nil {
			return err
		}
		cfg.Timezone, err = prompt("Timezone", cfg.Timezone)
		if err != nil {
			return err
		}
		cfg.DataDir, err = prompt("Data directory", cfg.DataDir)
		if err != nil {
			return err
		}

		if err := config.Save(cfg); err != nil {
			return fmt.Errorf("saving config: %w", err)
		}
		fmt.Println("Wrote .kitrc")
	}

	keybindingsPath, err := tmux.KeybindingsFilePath()
	if err != nil {
		return err
	}
	if err := tmux.WriteKeybindingsFile(keybindingsPath); err != nil {
		return fmt.Errorf("writing keybindings: %w", err)
	}
	tmuxConfPath, err := tmux.TmuxConfPath()
	if err != nil {
		return err
	}
	if setupNonInteractive {
		fmt.Printf("Wrote keybindings to %s\n", keybindingsPath)
		return nil
	}

	sourceLine := tmux.SourceFileLine(keybindingsPath)
	fmt.Printf("\nAdd this line to %s:\n  %s\n\n", tmuxConfPath, sourceLine)

	yes, err := promptYN("Add it automatically", true)
	if err != nil {
		return err
	}
	if yes {
		added, err := tmux.AddSourceFileLine(tmuxConfPath, keybindingsPath)
		if err != nil {
			return err
		}
		if added {
			fmt.Printf("Added source-file line to %s\n", tmuxConfPath)
		} else {
			fmt.Println("source-file line already present, no changes made")
		}
	}

	fmt.Println("\nSetup complete. Reload tmux with: tmux source ~/.tmux.conf")
	return nil
}

// --- kit open ---

var (
	openList   bool
	openStage  bool
	openNew    bool
	openInsert bool
	openTopic  string
	openItem   string
)

var openCmd = &cobra.Command{
	Use:   "open <tool>",
	Short: "Open a tool (todo, notes, junk, calc)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		var flags []string
		if openList {
			flags = append(flags, "--list")
		}
		if openStage {
			flags = append(flags, "--stage")
		}
		if openNew {
			flags = append(flags, "--new")
		}
		if openInsert {
			flags = append(flags, "--insert")
		}
		if openTopic != "" {
			flags = append(flags, "--topic="+openTopic)
		}
		if openItem != "" {
			flags = append(flags, "--item="+openItem)
		}
		switch args[0] {
		case "todo":
			return todo.Open(cfg, flags)
		case "notes":
			return notes.Open(cfg, flags)
		case "junk":
			return junk.Open(cfg, flags)
		case "calc":
			return calc.Open(cfg, flags)
		default:
			return fmt.Errorf("unknown tool %q (choices: todo, notes, junk, calc)", args[0])
		}
	},
}

func init() {
	openCmd.Flags().BoolVar(&openList, "list", false, "Open the combined list (todo only)")
	openCmd.Flags().BoolVar(&openStage, "stage", false, "Open the staging file (todo only)")
	openCmd.Flags().BoolVar(&openInsert, "insert", false, "Open in insert mode (todo only)")
	openCmd.Flags().BoolVar(&openNew, "new", false, "Prompt for topic/item and create a new junk file (CLI fallback)")
	openCmd.Flags().StringVar(&openTopic, "topic", "", "Topic for new junk file (default: scratch)")
	openCmd.Flags().StringVar(&openItem, "item", "", "Item name for new junk file (default: item)")
}

// --- kit toggle ---

var toggleCmd = &cobra.Command{
	Use:   "toggle <tool>",
	Short: "Toggle a tool's popup open or closed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		switch args[0] {
		case "todo":
			return todo.Toggle(cfg)
		case "junk":
			return junk.Toggle(cfg)
		default:
			return fmt.Errorf("toggle not supported for %q", args[0])
		}
	},
}

// --- kit flush ---

var flushCmd = &cobra.Command{
	Use:   "flush <tool>",
	Short: "Flush a tool's staging area (todo, notes, calc, all)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		switch args[0] {
		case "todo":
			return todo.Flush(cfg)
		case "notes":
			return notes.Flush(cfg)
		case "calc":
			return calc.Flush(cfg)
		case "all":
			if err := todo.Flush(cfg); err != nil {
				return err
			}
			if err := notes.Flush(cfg); err != nil {
				return err
			}
			return calc.Flush(cfg)
		default:
			return fmt.Errorf("unknown tool %q (choices: todo, notes, calc, all)", args[0])
		}
	},
}

// --- kit flush-reopen ---

var flushReopenCmd = &cobra.Command{
	Use:   "flush-reopen <tool>",
	Short: "Flush and reopen — used by keybindings to flush then show the right file",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		switch args[0] {
		case "todo":
			return todo.FlushAndReopen(cfg)
		default:
			return fmt.Errorf("flush-reopen not supported for %q", args[0])
		}
	},
}

// --- kit status ---

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show what hasn't been flushed yet",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Println("kit status: not yet implemented")
		return nil
	},
}

// --- kit install ---

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Alias for init + setup",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := runInit(cmd, args); err != nil {
			return err
		}
		return runSetup(cmd, args)
	},
}

// --- kit uninstall ---

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Remove tmux config lines, optionally delete ~/kit",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		keybindingsPath, err := tmux.KeybindingsFilePath()
		if err != nil {
			return err
		}
		tmuxConfPath, err := tmux.TmuxConfPath()
		if err != nil {
			return err
		}
		if err := tmux.RemoveSourceFileLine(tmuxConfPath, keybindingsPath); err != nil {
			return err
		}
		fmt.Printf("Removed source-file line from %s\n", tmuxConfPath)

		dataDir, err := config.DataDirPath(cfg.DataDir)
		if err != nil {
			return err
		}
		yes, err := promptYN(fmt.Sprintf("Delete data directory %s", dataDir), false)
		if err != nil {
			return err
		}
		if yes {
			if err := os.RemoveAll(dataDir); err != nil {
				return fmt.Errorf("deleting data dir: %w", err)
			}
			fmt.Printf("Deleted %s\n", dataDir)
		}
		return nil
	},
}

// --- kit tmux-conf ---

var tmuxConfCmd = &cobra.Command{
	Use:   "tmux-conf",
	Short: "Print the tmux keybinding config to stdout",
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Print(tmux.KeybindingsContent())
		return nil
	},
}
