package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// HistoryEntry stores metadata for a completed focus-stack run under <baseDir>/history/<id>.
type HistoryEntry struct {
	ID           string             `json:"id"`
	Timestamp    string             `json:"timestamp"`
	Dir          string             `json:"dir"`
	InputDir     string             `json:"inputDir,omitempty"`
	OutputFile   string             `json:"outputFile"`
	OutputFiles  []string           `json:"outputFiles,omitempty"`
	View3DFile   string             `json:"view3DFile"`
	DepthFile    string             `json:"depthFile"`
	FileCount    int                `json:"fileCount"`
	FirstFile    string             `json:"firstFile"`
	LastFile     string             `json:"lastFile"`
	DurationMs   int64              `json:"durationMs"`
	Command      string             `json:"command"`
	SizeBytes    int64              `json:"sizeBytes"`
	StackOptions *StackOptions      `json:"stackOptions,omitempty"`
	Corrections  *CorrectionOptions `json:"corrections,omitempty"`
}

func (a *App) historyDir() string {
	return filepath.Join(a.baseDir, "history")
}

func (a *App) snapshotConfig() (*StackOptions, *CorrectionOptions) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var opts *StackOptions
	var corr *CorrectionOptions
	if a.lastOpts != nil {
		c := *a.lastOpts
		opts = &c
	}
	if a.lastCorr != nil {
		c := *a.lastCorr
		corr = &c
	}
	return opts, corr
}

func copyInputFilesToHistory(paths []string, entryDir string) (string, int) {
	if len(paths) == 0 {
		return "", 0
	}
	inputDir := filepath.Join(entryDir, "input")
	if err := os.MkdirAll(inputDir, 0755); err != nil {
		return "", 0
	}
	copied := 0
	for _, src := range paths {
		info, err := os.Stat(src)
		if err != nil || info.IsDir() {
			continue
		}
		dst := filepath.Join(inputDir, filepath.Base(src))
		if err := copyFile(src, dst); err == nil {
			copied++
		}
	}
	if copied == 0 {
		_ = os.RemoveAll(inputDir)
		return "", 0
	}
	return inputDir, copied
}

func (a *App) computeArchiveSignature(targetDir string) string {
	var parts []string
	addDir := func(dir, prefix string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			parts = append(parts, fmt.Sprintf("%s/%s:%d:%d", prefix, e.Name(), info.Size(), info.ModTime().UnixNano()))
		}
	}
	addDir(targetDir, "in")
	addDir(filepath.Join(targetDir, "r"), "out")
	v3d := filepath.Join(a.baseDir, "3dview.png")
	if info, err := os.Stat(v3d); err == nil && !info.IsDir() {
		parts = append(parts, fmt.Sprintf("3d:%d:%d", info.Size(), info.ModTime().UnixNano()))
	}
	sort.Strings(parts)
	opts, corr := a.snapshotConfig()
	if opts != nil {
		if b, err := json.Marshal(opts); err == nil {
			parts = append(parts, "opts:"+string(b))
		}
	}
	if corr != nil {
		if b, err := json.Marshal(corr); err == nil {
			parts = append(parts, "corr:"+string(b))
		}
	}
	return strings.Join(parts, "|")
}

func (a *App) archiveOnExit(targetDir string) {
	sig := a.computeArchiveSignature(targetDir)
	if sig == "" {
		return
	}
	a.mu.Lock()
	unchanged := sig == a.lastHistorySig
	a.mu.Unlock()
	if unchanged {
		return
	}
	if _, _, err := a.archiveWithReason(targetDir, "Archived on exit"); err == nil {
		a.mu.Lock()
		a.lastHistorySig = sig
		a.mu.Unlock()
	}
}

func (a *App) saveHistoryEntry(opts StackOptions, paths []string, durationMs int64, cmdPreview string) error {
	if err := os.MkdirAll(a.historyDir(), 0755); err != nil {
		return err
	}
	now := time.Now()
	id := now.Format("20060102-150405")
	entryDir := filepath.Join(a.historyDir(), id)
	// Avoid collision if two runs finish within the same second.
	if _, err := os.Stat(entryDir); err == nil {
		id = now.Format("20060102-150405-000")
		entryDir = filepath.Join(a.historyDir(), id)
	}
	if err := os.MkdirAll(entryDir, 0755); err != nil {
		return err
	}

	_, lastCorr := a.snapshotConfig()
	optsCopy := opts
	entry := HistoryEntry{
		ID:           id,
		Timestamp:    now.Format("2006-01-02 15:04:05"),
		Dir:          entryDir,
		FileCount:    len(paths),
		DurationMs:   durationMs,
		Command:      cmdPreview,
		StackOptions: &optsCopy,
		Corrections:  lastCorr,
	}
	if len(paths) > 0 {
		entry.FirstFile = filepath.Base(paths[0])
		entry.LastFile = filepath.Base(paths[len(paths)-1])
	}

	// Copy all input images into <entryDir>/input/.
	if inDir, _ := copyInputFilesToHistory(paths, entryDir); inDir != "" {
		entry.InputDir = inDir
	}

	copiedOutputs := make(map[string]bool)
	copyOutputFile := func(src, dstName string) (string, int64) {
		if strings.TrimSpace(src) == "" {
			return "", 0
		}
		info, err := os.Stat(src)
		if err != nil || info.IsDir() {
			return "", 0
		}
		key := strings.ToLower(dstName)
		if copiedOutputs[key] {
			dst := filepath.Join(entryDir, dstName)
			return dst, info.Size()
		}
		dst := filepath.Join(entryDir, dstName)
		if err := copyFile(src, dst); err != nil {
			return "", 0
		}
		copiedOutputs[key] = true
		entry.OutputFiles = append(entry.OutputFiles, dst)
		return dst, info.Size()
	}

	if opts.OutputPath != "" {
		ext := filepath.Ext(opts.OutputPath)
		if ext == "" {
			ext = ".jpg"
		}
		outPath, sz := copyOutputFile(opts.OutputPath, "output"+ext)
		entry.OutputFile = outPath
		entry.SizeBytes = sz
	}
	if opts.Enable3DView && opts.View3DPath != "" {
		p, _ := copyOutputFile(opts.View3DPath, "3dview"+filepath.Ext(opts.View3DPath))
		entry.View3DFile = p
	}
	if opts.EnableDepth && opts.DepthPath != "" {
		p, _ := copyOutputFile(opts.DepthPath, "depthmap"+filepath.Ext(opts.DepthPath))
		entry.DepthFile = p
	}

	// Also copy any other files in <inputDir>/r/ (e.g., corrected copies, renamed outputs, steps).
	if strings.TrimSpace(opts.InputDir) != "" {
		rDir := filepath.Join(opts.InputDir, "r")
		if rEntries, err := os.ReadDir(rDir); err == nil {
			for _, e := range rEntries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				copyOutputFile(filepath.Join(rDir, name), name)
			}
		}
	}

	metaBytes, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(entryDir, "entry.json"), metaBytes, 0644); err != nil {
		return err
	}
	sig := a.computeArchiveSignature(opts.InputDir)
	a.mu.Lock()
	a.lastHistorySig = sig
	a.mu.Unlock()
	return nil
}

// archiveBeforeDrop copies existing input images, all output files (everything
// in targetDir/r plus baseDir/3dview.png if present), and current config into a
// new history entry folder. Returns the history entry ID and archived file count.
func (a *App) archiveBeforeDrop(targetDir string) (string, int, error) {
	return a.archiveWithReason(targetDir, "Archived before drop")
}

func (a *App) archiveWithReason(targetDir string, reason string) (string, int, error) {
	var inputPaths []string
	if inEntries, err := os.ReadDir(targetDir); err == nil {
		for _, e := range inEntries {
			if !e.IsDir() && matchesFilter(e.Name(), "all") {
				inputPaths = append(inputPaths, filepath.Join(targetDir, e.Name()))
			}
		}
		sort.Slice(inputPaths, func(i, j int) bool {
			return strings.ToLower(filepath.Base(inputPaths[i])) < strings.ToLower(filepath.Base(inputPaths[j]))
		})
	}

	rDir := filepath.Join(targetDir, "r")
	var outputFiles []string
	if entries, err := os.ReadDir(rDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				outputFiles = append(outputFiles, filepath.Join(rDir, e.Name()))
			}
		}
	}
	view3DPath := filepath.Join(a.baseDir, "3dview.png")
	has3D := false
	if info, err := os.Stat(view3DPath); err == nil && !info.IsDir() {
		has3D = true
	}

	if len(outputFiles) == 0 && !has3D && len(inputPaths) == 0 {
		return "", 0, nil
	}

	if err := os.MkdirAll(a.historyDir(), 0755); err != nil {
		return "", 0, err
	}
	now := time.Now()
	id := now.Format("20060102-150405")
	entryDir := filepath.Join(a.historyDir(), id)
	if _, err := os.Stat(entryDir); err == nil {
		id = now.Format("20060102-150405-000")
		entryDir = filepath.Join(a.historyDir(), id)
	}
	if err := os.MkdirAll(entryDir, 0755); err != nil {
		return "", 0, err
	}

	lastOpts, lastCorr := a.snapshotConfig()
	entry := HistoryEntry{
		ID:           id,
		Timestamp:    now.Format("2006-01-02 15:04:05"),
		Dir:          entryDir,
		Command:      reason,
		FileCount:    len(inputPaths),
		StackOptions: lastOpts,
		Corrections:  lastCorr,
	}
	if len(inputPaths) > 0 {
		entry.FirstFile = filepath.Base(inputPaths[0])
		entry.LastFile = filepath.Base(inputPaths[len(inputPaths)-1])
	}

	archived := 0
	if inDir, inCopied := copyInputFilesToHistory(inputPaths, entryDir); inDir != "" {
		entry.InputDir = inDir
		archived += inCopied
	}

	for _, src := range outputFiles {
		name := filepath.Base(src)
		dst := filepath.Join(entryDir, name)
		if err := copyFile(src, dst); err != nil {
			continue
		}
		archived++
		entry.OutputFiles = append(entry.OutputFiles, dst)
		info, _ := os.Stat(dst)
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "depthmap") {
			entry.DepthFile = dst
		} else if matchesFilter(name, "all") && entry.OutputFile == "" {
			entry.OutputFile = dst
			if info != nil {
				entry.SizeBytes = info.Size()
			}
		}
	}

	if has3D {
		dst := filepath.Join(entryDir, "3dview.png")
		if err := copyFile(view3DPath, dst); err == nil {
			entry.View3DFile = dst
			entry.OutputFiles = append(entry.OutputFiles, dst)
			archived++
		}
	}

	if archived == 0 {
		_ = os.RemoveAll(entryDir)
		return "", 0, nil
	}

	metaBytes, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return id, archived, err
	}
	if err := os.WriteFile(filepath.Join(entryDir, "entry.json"), metaBytes, 0644); err != nil {
		return id, archived, err
	}
	sig := a.computeArchiveSignature(targetDir)
	a.mu.Lock()
	a.lastHistorySig = sig
	a.mu.Unlock()
	return id, archived, nil
}

// ListHistory returns all saved history entries sorted newest first.
func (a *App) ListHistory() ([]HistoryEntry, error) {
	dir := a.historyDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []HistoryEntry{}, nil
		}
		return nil, err
	}

	result := make([]HistoryEntry, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		metaPath := filepath.Join(dir, e.Name(), "entry.json")
		data, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var item HistoryEntry
		if err := json.Unmarshal(data, &item); err != nil {
			continue
		}
		item.Dir = filepath.Join(dir, e.Name())
		result = append(result, item)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].ID > result[j].ID
	})
	return result, nil
}

// DeleteHistoryEntry permanently removes a history entry folder from <baseDir>/history.
func (a *App) DeleteHistoryEntry(id string) error {
	cleanID := filepath.Base(strings.TrimSpace(id))
	if cleanID == "" || cleanID == "." || cleanID == ".." {
		return fmt.Errorf("invalid history entry id")
	}
	target := filepath.Join(a.historyDir(), cleanID)
	rel, err := filepath.Rel(a.historyDir(), target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid history entry path")
	}
	return os.RemoveAll(target)
}

// OpenHistoryRoot opens <baseDir>/history in Explorer, creating it if needed.
func (a *App) OpenHistoryRoot() error {
	if err := os.MkdirAll(a.historyDir(), 0755); err != nil {
		return err
	}
	return a.OpenPath(a.historyDir())
}
