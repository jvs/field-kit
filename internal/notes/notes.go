package notes

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jvs/field-kit/internal/config"
	"github.com/jvs/field-kit/internal/gitutil"
	"github.com/jvs/field-kit/internal/tmux"
)

const sessionName = "field notes"
const windowName = "kit-notes"

func Open(cfg config.Config, args []string) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}

	// Auto-flush any files from previous days before opening.
	if err := maybeAutoFlush(dataDir, cfg.CommitInterval); err != nil {
		return err
	}

	forceNew := contains(args, "--new")
	target, err := resolveTarget(dataDir, forceNew)
	if err != nil {
		return err
	}

	notesDir := filepath.Join(dataDir, "notes")
	if os.Getenv("TMUX") == "" {
		return tmux.RunDirect(fmt.Sprintf("cd '%s' && %s '%s'", notesDir, cfg.Editor, target))
	}

	return openInSession(cfg, notesDir, target)
}

func Flush(cfg config.Config) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}
	return doFlush(dataDir, cfg.CommitInterval)
}

// resolveTarget returns the path to the notes file to open.
// If forceNew is true, always creates a new timestamped file.
// Otherwise returns the most recent file for today, or creates one.
func resolveTarget(dataDir string, forceNew bool) (string, error) {
	todayDir := filepath.Join(dataDir, "notes", "today")
	today := time.Now().Format("2006-01-02")

	if forceNew {
		return newFile(todayDir)
	}

	entries, err := os.ReadDir(todayDir)
	if err != nil {
		return "", fmt.Errorf("reading today dir: %w", err)
	}

	var todayFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), today) && strings.HasSuffix(e.Name(), ".md") {
			todayFiles = append(todayFiles, e.Name())
		}
	}

	if len(todayFiles) == 0 {
		return newFile(todayDir)
	}

	sort.Strings(todayFiles)
	return filepath.Join(todayDir, todayFiles[len(todayFiles)-1]), nil
}

// newFile creates a new empty timestamped file and returns its path.
func newFile(todayDir string) (string, error) {
	if err := os.MkdirAll(todayDir, 0755); err != nil {
		return "", fmt.Errorf("creating today dir: %w", err)
	}
	ts := time.Now().Format("2006-01-02-T-15-04-05")
	path := filepath.Join(todayDir, ts+".md")
	if err := os.WriteFile(path, []byte{}, 0644); err != nil {
		return "", fmt.Errorf("creating notes file: %w", err)
	}
	return path, nil
}

// maybeAutoFlush flushes files from before today if any exist.
func maybeAutoFlush(dataDir string, commitInterval int) error {
	todayDir := filepath.Join(dataDir, "notes", "today")
	today := time.Now().Format("2006-01-02")

	entries, err := os.ReadDir(todayDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading today dir: %w", err)
	}

	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && !strings.HasPrefix(e.Name(), today) {
			return doFlush(dataDir, commitInterval)
		}
	}
	return nil
}

// openInSession ensures the "field notes" session has a kit-notes window open
// on target. When nvim exits, the command automatically switches the client
// back to the previous session. The keybinding handles the initial switch in.
func openInSession(cfg config.Config, notesDir, target string) error {
	// Append switch-client -l so the client returns to the previous session
	// automatically when nvim exits.
	cmd := fmt.Sprintf("cd '%s' && %s '%s' ; tmux switch-client -l", notesDir, cfg.Editor, target)

	if !tmux.SessionExists(sessionName) {
		// Create the session with kit-notes as the only window — no default
		// shell window that the user could end up stranded in.
		return tmux.NewSessionWithWindow(sessionName, windowName, notesDir, cmd)
	}

	// Session exists. Kill the current kit-notes window before replacing it.
	// Use KillWindow (not GracefulCloseWindow) to avoid detaching the user's
	// client from their own session when they press M-F while already in notes.
	tmux.KillWindow(sessionName, windowName)

	// If killing kit-notes destroyed the session (it was the only window),
	// recreate cleanly rather than failing.
	if !tmux.SessionExists(sessionName) {
		return tmux.NewSessionWithWindow(sessionName, windowName, notesDir, cmd)
	}

	if err := tmux.NewDetachedWindow(sessionName, windowName, notesDir, cmd); err != nil {
		return err
	}
	return tmux.SelectWindow(sessionName, windowName)
}

// doFlush processes all files in notes/today/ and routes their content to topic files.
func doFlush(dataDir string, commitInterval int) error {
	todayDir := filepath.Join(dataDir, "notes", "today")
	topicsDir := filepath.Join(dataDir, "notes", "topics")

	entries, err := os.ReadDir(todayDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading today dir: %w", err)
	}

	var flushed bool
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		path := filepath.Join(todayDir, e.Name())
		date := dateFromFilename(e.Name())
		if err := processFile(path, date, topicsDir); err != nil {
			return err
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("removing %s: %w", path, err)
		}
		flushed = true
	}

	if !flushed {
		return nil
	}
	return gitutil.MaybeCommit(dataDir, "flush: notes", true, commitInterval)
}

// dateFromFilename extracts YYYY-MM-DD from a filename like 2026-04-02-T-14-30-00.md.
func dateFromFilename(name string) string {
	name = strings.TrimSuffix(name, ".md")
	if len(name) >= 10 {
		return name[:10]
	}
	return time.Now().Format("2006-01-02")
}

// processFile parses a single notes file and appends its sections to topic files.
func processFile(path, date, topicsDir string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}

	for _, sec := range parseSections(string(data)) {
		if err := appendToTopic(topicsDir, sec.slug, sec.heading, date, sec.content); err != nil {
			return err
		}
	}
	return nil
}

type section struct {
	slug    string // normalized topic name used as filename
	heading string // original heading text, used only when creating the file
	content string // trimmed content, heading line excluded
}

// parseSections splits content by # headings and returns ordered sections.
// Content before the first heading goes to the implicit "notes" topic.
// Empty sections are omitted. If the same heading slug appears more than once
// in the file, their content is merged under a single section.
func parseSections(content string) []section {
	type entry struct {
		slug    string
		heading string
		buf     strings.Builder
	}

	var order []string
	entries := map[string]*entry{}

	getOrAdd := func(slug, heading string) *entry {
		if e, ok := entries[slug]; ok {
			return e
		}
		e := &entry{slug: slug, heading: heading}
		entries[slug] = e
		order = append(order, slug)
		return e
	}

	current := getOrAdd("notes", "Notes")

	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "# ") {
			heading := strings.TrimPrefix(line, "# ")
			slug := slugify(heading)
			current = getOrAdd(slug, heading)
			// heading line itself is not written into the content
		} else {
			current.buf.WriteString(line)
			current.buf.WriteByte('\n')
		}
	}

	var result []section
	for _, slug := range order {
		e := entries[slug]
		trimmed := strings.TrimSpace(e.buf.String())
		if trimmed == "" {
			continue
		}
		result = append(result, section{
			slug:    e.slug,
			heading: e.heading,
			content: trimmed,
		})
	}
	return result
}

var nonAlphaNum = regexp.MustCompile(`[^a-z0-9]+`)

// slugify normalizes a heading to a topic filename: lowercase, hyphens, no special chars.
func slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = nonAlphaNum.ReplaceAllString(s, "")
	s = strings.Trim(s, "-")
	if s == "" {
		return "notes"
	}
	return s
}

// appendToTopic appends content to the topic file under a ## date subheader.
// If the file is new, it is created with the original heading as an h1 at the top.
func appendToTopic(topicsDir, slug, heading, date, content string) error {
	if err := os.MkdirAll(topicsDir, 0755); err != nil {
		return fmt.Errorf("creating topics dir: %w", err)
	}
	path := filepath.Join(topicsDir, slug+".md")

	existing, err := os.ReadFile(path)
	isNew := os.IsNotExist(err)
	if err != nil && !isNew {
		return fmt.Errorf("reading topic file %s: %w", path, err)
	}

	var buf strings.Builder
	if isNew {
		buf.WriteString("# ")
		buf.WriteString(heading)
		buf.WriteByte('\n')
	} else {
		buf.Write(existing)
		if !strings.HasSuffix(string(existing), "\n") {
			buf.WriteByte('\n')
		}
	}
	buf.WriteString("\n## ")
	buf.WriteString(date)
	buf.WriteString("\n\n")
	buf.WriteString(content)
	buf.WriteByte('\n')

	return os.WriteFile(path, []byte(buf.String()), 0644)
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
