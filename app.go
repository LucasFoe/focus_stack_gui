package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct holds application state and bound methods.
type App struct {
	ctx     context.Context
	baseDir string
	exePath string

	mu             sync.Mutex
	cancel         context.CancelFunc
	run            bool
	lastOpts       *StackOptions
	lastCorr       *CorrectionOptions
	lastHistorySig string
}

// AppInfo describes the discovered focus-stack installation and default paths.
type AppInfo struct {
	BaseDir           string `json:"baseDir"`
	ExePath           string `json:"exePath"`
	ExeFound          bool   `json:"exeFound"`
	Version           string `json:"version"`
	DefaultInputDir   string `json:"defaultInputDir"`
	DefaultOutputPath string `json:"defaultOutputPath"`
	Default3DViewPath string `json:"default3DViewPath"`
	DefaultDepthPath  string `json:"defaultDepthPath"`
	ConfigPath         string `json:"configPath"`
	ExternalViewer     string `json:"externalViewer"`
	ExternalViewerArgs string `json:"externalViewerArgs"`
}

// ViewerConfig stores external image viewer settings from focus-stack-gui.ini.
type ViewerConfig struct {
	Path string `json:"path"`
	Args string `json:"args"`
}

// InputFile describes a discovered image file in the input directory.
type InputFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// StackOptions represents CLI options passed to focus-stack.exe.
type StackOptions struct {
	InputDir     string `json:"inputDir"`
	FileFilter   string `json:"fileFilter"` // "tif", "jpg", "png", "all"
	OutputPath   string `json:"outputPath"`
	Enable3DView bool   `json:"enable3DView"`
	View3DPath   string `json:"view3DPath"`
	View3DPoint  string `json:"view3DPoint"`
	EnableDepth  bool   `json:"enableDepth"`
	DepthPath    string `json:"depthPath"`
	SaveSteps    bool   `json:"saveSteps"`
	JPGQuality   int    `json:"jpgQuality"`
	NoCrop       bool   `json:"noCrop"`

	// Alignment
	Reference           string `json:"reference"`
	GlobalAlign         bool   `json:"globalAlign"`
	FullResolutionAlign bool   `json:"fullResolutionAlign"`
	NoWhitebalance      bool   `json:"noWhitebalance"`
	NoContrast          bool   `json:"noContrast"`
	NoTransform         bool   `json:"noTransform"`
	AlignOnly           bool   `json:"alignOnly"`
	AlignKeepSize       bool   `json:"alignKeepSize"`
	NoAlign             bool   `json:"noAlign"`

	// Merge
	Consistency int     `json:"consistency"`
	Denoise     float64 `json:"denoise"`

	// Depth map
	DepthThreshold int `json:"depthThreshold"`
	DepthSmoothXY  int `json:"depthSmoothXY"`
	DepthSmoothZ   int `json:"depthSmoothZ"`
	RemoveBg       int `json:"removeBg"`
	HaloRadius     int `json:"haloRadius"`

	// Performance
	Threads   int  `json:"threads"`
	BatchSize int  `json:"batchSize"`
	NoOpenCL  bool `json:"noOpenCL"`

	Verbose bool `json:"verbose"`
}

// RunResult is emitted when focus-stack.exe finishes.
type RunResult struct {
	Success    bool     `json:"success"`
	Cancelled  bool     `json:"cancelled"`
	ExitCode   int      `json:"exitCode"`
	Error      string   `json:"error"`
	DurationMs int64    `json:"durationMs"`
	Command    string   `json:"command"`
	OutputPath string   `json:"outputPath"`
	View3DPath string   `json:"view3DPath"`
	DepthPath  string   `json:"depthPath"`
	Files      []string `json:"files"`
}

// ClearResult reports what ClearWorkDir removed.
type ClearResult struct {
	DeletedCount int    `json:"deletedCount"`
	Message      string `json:"message"`
}

// ImportResult reports what ImportDroppedFiles did.
type ImportResult struct {
	CopiedCount    int    `json:"copiedCount"`
	DeletedCount   int    `json:"deletedCount"`
	DetectedFilter string `json:"detectedFilter"`
	Message        string `json:"message"`
}

// NewApp creates a new App instance.
func NewApp() *App {
	baseDir, exePath := findFocusStack()
	return &App{
		baseDir: baseDir,
		exePath: exePath,
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(ctx context.Context) {
	a.CancelStack()
	inputDir := filepath.Join(a.baseDir, "work")
	a.mu.Lock()
	if a.lastOpts != nil && strings.TrimSpace(a.lastOpts.InputDir) != "" {
		inputDir = a.lastOpts.InputDir
	}
	a.mu.Unlock()
	a.archiveOnExit(inputDir)
}

func findFocusStack() (string, string) {
	candidates := []string{}
	if self, err := os.Executable(); err == nil {
		selfDir := filepath.Dir(self)
		candidates = append(candidates,
			selfDir,
			filepath.Clean(filepath.Join(selfDir, "..")),
			filepath.Clean(filepath.Join(selfDir, "..", "..")),
			filepath.Clean(filepath.Join(selfDir, "..", "..", "..")),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			wd,
			filepath.Clean(filepath.Join(wd, "..")),
		)
	}
	for _, dir := range candidates {
		exe := filepath.Join(dir, "focus-stack.exe")
		if info, err := os.Stat(exe); err == nil && !info.IsDir() {
			return dir, exe
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd, filepath.Join(wd, "focus-stack.exe")
	}
	return ".", "focus-stack.exe"
}

func (a *App) configPath() string {
	return filepath.Join(a.baseDir, "focus-stack-gui.ini")
}

func (a *App) ensureDefaultINI() {
	cfg := a.configPath()
	if _, err := os.Stat(cfg); err == nil {
		return
	}
	content := strings.Join([]string{
		"[viewer]",
		"; Optional path to an external image viewer executable.",
		"; Example: external_viewer=C:\\Program Files\\IrfanView\\i_view64.exe",
		"; Leave empty to use the Windows default viewer.",
		"external_viewer=",
		"; Optional command line parameters. Use {file} as placeholder for the image path.",
		"; If {file} is omitted, the image path is appended at the end.",
		"; Example: external_viewer_args=/one \"{file}\"",
		"external_viewer_args=",
		"",
	}, "\r\n")
	_ = os.WriteFile(cfg, []byte(content), 0644)
}

func (a *App) readViewerConfig() ViewerConfig {
	var cfg ViewerConfig
	data, err := os.ReadFile(a.configPath())
	if err != nil {
		return cfg
	}
	section := ""
	for _, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		if section == "viewer" || section == "" {
			if idx := strings.Index(line, "="); idx >= 0 {
				key := strings.ToLower(strings.TrimSpace(line[:idx]))
				val := strings.TrimSpace(line[idx+1:])
				switch key {
				case "external_viewer":
					cfg.Path = strings.Trim(val, `"`)
				case "external_viewer_args":
					cfg.Args = val
				}
			}
		}
	}
	return cfg
}

// GetViewerConfig returns the current external viewer path and command line parameters.
func (a *App) GetViewerConfig() ViewerConfig {
	a.ensureDefaultINI()
	return a.readViewerConfig()
}

// SaveViewerConfig writes external_viewer and external_viewer_args to focus-stack-gui.ini.
func (a *App) SaveViewerConfig(viewerPath, viewerArgs string) error {
	content := strings.Join([]string{
		"[viewer]",
		"; Optional path to an external image viewer executable.",
		"; Example: external_viewer=C:\\Program Files\\IrfanView\\i_view64.exe",
		"; Leave empty to use the Windows default viewer.",
		"external_viewer=" + strings.TrimSpace(viewerPath),
		"; Optional command line parameters. Use {file} as placeholder for the image path.",
		"; If {file} is omitted, the image path is appended at the end.",
		"; Example: external_viewer_args=/one \"{file}\"",
		"external_viewer_args=" + strings.TrimSpace(viewerArgs),
		"",
	}, "\r\n")
	return os.WriteFile(a.configPath(), []byte(content), 0644)
}

// PickExternalViewer opens a native file dialog to select an external viewer executable.
func (a *App) PickExternalViewer(currentPath string) (string, error) {
	dir := `C:\Program Files`
	if strings.TrimSpace(currentPath) != "" {
		dir = filepath.Dir(currentPath)
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select external image viewer executable",
		DefaultDirectory: dir,
		Filters: []runtime.FileFilter{
			{DisplayName: "Executables (*.exe)", Pattern: "*.exe"},
			{DisplayName: "All files (*.*)", Pattern: "*.*"},
		},
	})
}

func parseArgs(raw string, filePath string) ([]string, bool) {
	var args []string
	var cur strings.Builder
	inQuote := false
	usedFile := false

	flush := func() {
		tok := cur.String()
		cur.Reset()
		if tok == "" {
			return
		}
		if strings.Contains(tok, "{file}") {
			tok = strings.ReplaceAll(tok, "{file}", filePath)
			usedFile = true
		}
		args = append(args, tok)
	}

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && (ch == ' ' || ch == '\t') {
			flush()
			continue
		}
		cur.WriteByte(ch)
	}
	flush()
	return args, usedFile
}

// GetAppInfo returns installation and default path info.
func (a *App) GetAppInfo() AppInfo {
	a.ensureDefaultINI()
	vcfg := a.readViewerConfig()
	info := AppInfo{
		BaseDir:            a.baseDir,
		ExePath:            a.exePath,
		DefaultInputDir:    filepath.Join(a.baseDir, "work"),
		DefaultOutputPath:  filepath.Join(a.baseDir, "work", "r", "output.jpg"),
		Default3DViewPath:  filepath.Join(a.baseDir, "3dview.png"),
		DefaultDepthPath:   filepath.Join(a.baseDir, "work", "r", "depthmap.png"),
		ConfigPath:         a.configPath(),
		ExternalViewer:     vcfg.Path,
		ExternalViewerArgs: vcfg.Args,
	}
	if st, err := os.Stat(a.exePath); err == nil && !st.IsDir() {
		info.ExeFound = true
		cmd := exec.Command(a.exePath, "--version")
		cmd.Dir = a.baseDir
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if out, err := cmd.Output(); err == nil {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) > 0 {
				info.Version = strings.TrimSpace(lines[0])
			}
		}
	}
	return info
}

func matchesFilter(name, filter string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "tif", "tiff", "*.tif", "*.tiff":
		return ext == ".tif" || ext == ".tiff"
	case "jpg", "jpeg", "*.jpg", "*.jpeg":
		return ext == ".jpg" || ext == ".jpeg"
	case "png", "*.png":
		return ext == ".png"
	default:
		return ext == ".tif" || ext == ".tiff" || ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".bmp" || ext == ".webp"
	}
}

// ScanInputDir returns matching image files in dir, sorted by name.
func (a *App) ScanInputDir(dir string, filter string) ([]InputFile, error) {
	if strings.TrimSpace(dir) == "" {
		dir = filepath.Join(a.baseDir, "work")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []InputFile{}, err
	}
	files := make([]InputFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !matchesFilter(entry.Name(), filter) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, InputFile{
			Name: entry.Name(),
			Path: filepath.Join(dir, entry.Name()),
			Size: info.Size(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	return files, nil
}

// PickInputDir opens a native folder picker dialog.
func (a *App) PickInputDir(defaultDir string) (string, error) {
	if defaultDir == "" {
		defaultDir = a.baseDir
	}
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select input image folder",
		DefaultDirectory: defaultDir,
	})
}

// PickOutputFile opens a native save file dialog.
func (a *App) PickOutputFile(defaultPath string) (string, error) {
	dir := a.baseDir
	filename := "output.jpg"
	if defaultPath != "" {
		dir = filepath.Dir(defaultPath)
		filename = filepath.Base(defaultPath)
	}
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Select output image path",
		DefaultDirectory: dir,
		DefaultFilename:  filename,
		Filters: []runtime.FileFilter{
			{DisplayName: "Images (*.jpg;*.png;*.tif)", Pattern: "*.jpg;*.jpeg;*.png;*.tif;*.tiff"},
		},
	})
}

// OpenPath opens a file or folder in the OS default handler / Explorer.
// For image files, uses external_viewer from focus-stack-gui.ini when configured.
func (a *App) OpenPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("empty path")
	}
	clean := filepath.Clean(path)
	st, err := os.Stat(clean)
	if err != nil {
		return err
	}
	if !st.IsDir() && matchesFilter(filepath.Base(clean), "all") {
		vcfg := a.readViewerConfig()
		if vcfg.Path != "" {
			if _, err := os.Stat(vcfg.Path); err != nil {
				return fmt.Errorf("external_viewer not found: %s (check %s)", vcfg.Path, a.configPath())
			}
			args, usedFile := parseArgs(vcfg.Args, clean)
			if !usedFile {
				args = append(args, clean)
			}
			cmd := exec.Command(vcfg.Path, args...)
			return cmd.Start()
		}
	}
	cmd := exec.Command("cmd", "/c", "start", "", clean)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// OpenConfigFile opens focus-stack-gui.ini in the default text editor.
func (a *App) OpenConfigFile() error {
	a.ensureDefaultINI()
	return a.OpenPath(a.configPath())
}

// FileExists checks whether a file exists and returns its modification unix ms and size.
func (a *App) FileStat(path string) (map[string]interface{}, error) {
	clean := filepath.Clean(path)
	info, err := os.Stat(clean)
	if err != nil {
		return map[string]interface{}{"exists": false}, nil
	}
	return map[string]interface{}{
		"exists": !info.IsDir(),
		"size":   info.Size(),
		"modMs":  info.ModTime().UnixMilli(),
		"path":   clean,
	}, nil
}

func (a *App) buildArgs(opts StackOptions, inputFiles []string) []string {
	args := make([]string, 0, 24+len(inputFiles))

	if opts.OutputPath != "" {
		args = append(args, "--output="+opts.OutputPath)
	}
	if opts.Enable3DView && opts.View3DPath != "" {
		args = append(args, "--3dview="+opts.View3DPath)
		if strings.TrimSpace(opts.View3DPoint) != "" && strings.TrimSpace(opts.View3DPoint) != "1:1:1:2" {
			args = append(args, "--3dviewpoint="+strings.TrimSpace(opts.View3DPoint))
		}
	}
	if opts.EnableDepth && opts.DepthPath != "" {
		args = append(args, "--depthmap="+opts.DepthPath)
	}
	if opts.SaveSteps {
		args = append(args, "--save-steps")
	}
	if opts.JPGQuality > 0 && opts.JPGQuality != 95 {
		args = append(args, "--jpgquality="+strconv.Itoa(opts.JPGQuality))
	}
	if opts.NoCrop {
		args = append(args, "--nocrop")
	}

	// Alignment
	if opts.NoAlign {
		args = append(args, "--no-align")
	} else {
		if strings.TrimSpace(opts.Reference) != "" {
			args = append(args, "--reference="+strings.TrimSpace(opts.Reference))
		}
		if opts.GlobalAlign {
			args = append(args, "--global-align")
		}
		if opts.FullResolutionAlign {
			args = append(args, "--full-resolution-align")
		}
		if opts.NoWhitebalance {
			args = append(args, "--no-whitebalance")
		}
		if opts.NoContrast {
			args = append(args, "--no-contrast")
		}
		if opts.NoTransform {
			args = append(args, "--no-transform")
		}
		if opts.AlignOnly {
			args = append(args, "--align-only")
		}
		if opts.AlignKeepSize {
			args = append(args, "--align-keep-size")
		}
	}

	// Merge
	args = append(args, "--consistency="+strconv.Itoa(opts.Consistency))
	args = append(args, "--denoise="+strconv.FormatFloat(opts.Denoise, 'f', -1, 64))

	// Depth map
	args = append(args, "--depthmap-threshold="+strconv.Itoa(opts.DepthThreshold))
	if opts.DepthSmoothXY != 20 && opts.DepthSmoothXY >= 0 {
		args = append(args, "--depthmap-smooth-xy="+strconv.Itoa(opts.DepthSmoothXY))
	}
	if opts.DepthSmoothZ != 40 && opts.DepthSmoothZ >= 0 {
		args = append(args, "--depthmap-smooth-z="+strconv.Itoa(opts.DepthSmoothZ))
	}
	if opts.RemoveBg != 0 {
		args = append(args, "--remove-bg="+strconv.Itoa(opts.RemoveBg))
	}
	args = append(args, "--halo-radius="+strconv.Itoa(opts.HaloRadius))

	// Performance
	if opts.Threads > 0 {
		args = append(args, "--threads="+strconv.Itoa(opts.Threads))
	}
	if opts.BatchSize > 0 && opts.BatchSize != 8 {
		args = append(args, "--batchsize="+strconv.Itoa(opts.BatchSize))
	}
	if opts.NoOpenCL {
		args = append(args, "--no-opencl")
	}

	if opts.Verbose {
		args = append(args, "--verbose")
	}

	args = append(args, inputFiles...)
	return args
}

func formatCommand(exe string, args []string) string {
	quote := func(s string) string {
		if strings.ContainsAny(s, " \t") {
			return `"` + s + `"`
		}
		return s
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quote(filepath.Base(exe)))
	for _, arg := range args {
		parts = append(parts, quote(arg))
	}
	return strings.Join(parts, " ")
}

// GetCommandPreview returns the exact command string for the current options.
func (a *App) GetCommandPreview(opts StackOptions) string {
	files, err := a.ScanInputDir(opts.InputDir, opts.FileFilter)
	var names []string
	if err == nil && len(files) > 0 {
		if len(files) <= 4 {
			for _, f := range files {
				names = append(names, f.Path)
			}
		} else {
			names = append(names, files[0].Path, "...", fmt.Sprintf("(%d files)", len(files)), files[len(files)-1].Path)
		}
	} else {
		ext := opts.FileFilter
		if ext == "" || ext == "all" {
			ext = "*"
		}
		names = []string{filepath.Join(opts.InputDir, "*."+ext)}
	}
	return formatCommand(a.exePath, a.buildArgs(opts, names))
}

// RunStack starts focus-stack.exe asynchronously and streams output via events.
func (a *App) RunStack(opts StackOptions) error {
	a.mu.Lock()
	if a.run {
		a.mu.Unlock()
		return fmt.Errorf("focus-stack is already running")
	}
	a.mu.Unlock()

	if _, err := os.Stat(a.exePath); err != nil {
		return fmt.Errorf("focus-stack.exe not found at %s", a.exePath)
	}

	inputFiles, err := a.ScanInputDir(opts.InputDir, opts.FileFilter)
	if err != nil {
		return fmt.Errorf("failed to read input folder: %w", err)
	}
	if len(inputFiles) == 0 {
		return fmt.Errorf("no matching image files found in %s", opts.InputDir)
	}

	// Ensure output directories exist.
	for _, p := range []string{opts.OutputPath, opts.View3DPath, opts.DepthPath} {
		if strings.TrimSpace(p) != "" {
			if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
				return fmt.Errorf("failed to create output directory for %s: %w", p, err)
			}
		}
	}

	paths := make([]string, len(inputFiles))
	for i, f := range inputFiles {
		paths[i] = f.Path
	}

	args := a.buildArgs(opts, paths)
	cmdPreview := formatCommand(a.exePath, args)

	ctx, cancel := context.WithCancel(context.Background())
	optsCopy := opts
	a.mu.Lock()
	a.cancel = cancel
	a.run = true
	a.lastOpts = &optsCopy
	a.mu.Unlock()

	go func() {
		start := time.Now()
		defer func() {
			a.mu.Lock()
			a.cancel = nil
			a.run = false
			a.mu.Unlock()
		}()

		runtime.EventsEmit(a.ctx, "state", "running")
		runtime.EventsEmit(a.ctx, "log", fmt.Sprintf("> %s", cmdPreview))

		cmd := exec.CommandContext(ctx, a.exePath, args...)
		cmd.Dir = a.baseDir
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

		stdout, err := cmd.StdoutPipe()
		if err != nil {
			a.finishError(start, cmdPreview, opts, paths, err.Error(), -1, false)
			return
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			a.finishError(start, cmdPreview, opts, paths, err.Error(), -1, false)
			return
		}

		if err := cmd.Start(); err != nil {
			a.finishError(start, cmdPreview, opts, paths, err.Error(), -1, false)
			return
		}

		var wg sync.WaitGroup
		stream := func(r io.Reader) {
			defer wg.Done()
			scanner := bufio.NewScanner(r)
			buf := make([]byte, 0, 64*1024)
			scanner.Buffer(buf, 1024*1024)
			for scanner.Scan() {
				runtime.EventsEmit(a.ctx, "log", scanner.Text())
			}
		}
		wg.Add(2)
		go stream(stdout)
		go stream(stderr)
		wg.Wait()

		waitErr := cmd.Wait()
		duration := time.Since(start).Milliseconds()

		if ctx.Err() == context.Canceled {
			runtime.EventsEmit(a.ctx, "log", "--- Cancelled by user ---")
			runtime.EventsEmit(a.ctx, "state", "cancelled")
			runtime.EventsEmit(a.ctx, "complete", RunResult{
				Success:    false,
				Cancelled:  true,
				ExitCode:   -1,
				DurationMs: duration,
				Command:    cmdPreview,
				OutputPath: opts.OutputPath,
				View3DPath: opts.View3DPath,
				DepthPath:  opts.DepthPath,
				Files:      paths,
			})
			return
		}

		if waitErr != nil {
			code := -1
			if exitErr, ok := waitErr.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			}
			a.finishError(start, cmdPreview, opts, paths, waitErr.Error(), code, false)
			return
		}

		runtime.EventsEmit(a.ctx, "log", fmt.Sprintf("--- Finished in %.2fs ---", float64(duration)/1000.0))
		if err := a.saveHistoryEntry(opts, paths, duration, cmdPreview); err != nil {
			runtime.EventsEmit(a.ctx, "log", fmt.Sprintf("WARNING: failed to save history entry: %s", err))
		}
		runtime.EventsEmit(a.ctx, "state", "done")
		runtime.EventsEmit(a.ctx, "complete", RunResult{
			Success:    true,
			ExitCode:   0,
			DurationMs: duration,
			Command:    cmdPreview,
			OutputPath: opts.OutputPath,
			View3DPath: opts.View3DPath,
			DepthPath:  opts.DepthPath,
			Files:      paths,
		})
	}()

	return nil
}

func (a *App) finishError(start time.Time, cmdPreview string, opts StackOptions, paths []string, errMsg string, code int, cancelled bool) {
	runtime.EventsEmit(a.ctx, "log", fmt.Sprintf("ERROR: %s", errMsg))
	runtime.EventsEmit(a.ctx, "state", "error")
	runtime.EventsEmit(a.ctx, "complete", RunResult{
		Success:    false,
		Cancelled:  cancelled,
		ExitCode:   code,
		Error:      errMsg,
		DurationMs: time.Since(start).Milliseconds(),
		Command:    cmdPreview,
		OutputPath: opts.OutputPath,
		View3DPath: opts.View3DPath,
		DepthPath:  opts.DepthPath,
		Files:      paths,
	})
}

// SetWindowTheme updates the native window title bar theme ("system", "dark", "light").
func (a *App) SetWindowTheme(mode string) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "dark":
		runtime.WindowSetDarkTheme(a.ctx)
	case "light":
		runtime.WindowSetLightTheme(a.ctx)
	default:
		runtime.WindowSetSystemDefaultTheme(a.ctx)
	}
}

// QuitApp cancels any running stack job and exits the application cleanly.
func (a *App) QuitApp() {
	a.CancelStack()
	runtime.Quit(a.ctx)
}

// CancelStack stops the currently running focus-stack process if any.
func (a *App) CancelStack() {
	a.mu.Lock()
	cancel := a.cancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ImportDroppedFiles copies dropped image files (or images inside dropped folders)
// into targetDir, optionally clearing existing files in targetDir and targetDir/r first.
func (a *App) ImportDroppedFiles(paths []string, targetDir string, clearFirst bool) (ImportResult, error) {
	if strings.TrimSpace(targetDir) == "" {
		targetDir = filepath.Join(a.baseDir, "work")
	}
	targetDir = filepath.Clean(targetDir)

	// Collect all valid image files from dropped paths.
	var sources []string
	seen := make(map[string]bool)
	addFile := func(p string) {
		clean := filepath.Clean(p)
		key := strings.ToLower(clean)
		if seen[key] {
			return
		}
		if matchesFilter(filepath.Base(clean), "all") {
			seen[key] = true
			sources = append(sources, clean)
		}
	}

	for _, raw := range paths {
		clean := filepath.Clean(strings.TrimSpace(raw))
		if clean == "" {
			continue
		}
		info, err := os.Stat(clean)
		if err != nil {
			continue
		}
		if info.IsDir() {
			entries, err := os.ReadDir(clean)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() {
					addFile(filepath.Join(clean, e.Name()))
				}
			}
		} else {
			addFile(clean)
		}
	}

	if len(sources) == 0 {
		return ImportResult{}, fmt.Errorf("no supported image files found in drop")
	}

	// Refuse to clear if any source file is already inside targetDir (would delete itself).
	targetLower := strings.ToLower(targetDir)
	for _, src := range sources {
		if strings.ToLower(filepath.Dir(src)) == targetLower {
			clearFirst = false
			break
		}
	}

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return ImportResult{}, fmt.Errorf("failed to create input folder: %w", err)
	}

	deleted := 0
	archivedID := ""
	archivedCount := 0
	if clearFirst {
		if id, count, err := a.archiveBeforeDrop(targetDir); err == nil {
			archivedID = id
			archivedCount = count
		}
		res, err := a.ClearWorkDir(targetDir)
		if err != nil {
			return ImportResult{}, err
		}
		deleted = res.DeletedCount
		// Also remove baseDir/3dview.png if it exists.
		view3DPath := filepath.Join(a.baseDir, "3dview.png")
		if info, err := os.Stat(view3DPath); err == nil && !info.IsDir() {
			if err := os.Remove(view3DPath); err == nil {
				deleted++
			}
		}
	}

	extCounts := make(map[string]int)
	copied := 0
	for _, src := range sources {
		dst := filepath.Join(targetDir, filepath.Base(src))
		if strings.EqualFold(src, dst) {
			copied++
		} else {
			if err := copyFile(src, dst); err != nil {
				return ImportResult{CopiedCount: copied, DeletedCount: deleted}, fmt.Errorf("failed to copy %s: %w", filepath.Base(src), err)
			}
			copied++
		}
		ext := strings.ToLower(filepath.Ext(src))
		switch ext {
		case ".tif", ".tiff":
			extCounts["tif"]++
		case ".jpg", ".jpeg":
			extCounts["jpg"]++
		case ".png":
			extCounts["png"]++
		default:
			extCounts["all"]++
		}
	}

	filter := "all"
	if len(extCounts) == 1 {
		for k := range extCounts {
			filter = k
		}
	}

	msg := fmt.Sprintf("Imported %d image(s)", copied)
	if deleted > 0 && archivedCount > 0 {
		msg = fmt.Sprintf("Archived %d output file(s) to history/%s, cleared %d old file(s), and imported %d image(s)", archivedCount, archivedID, deleted, copied)
	} else if deleted > 0 {
		msg = fmt.Sprintf("Cleared %d old file(s) and imported %d image(s)", deleted, copied)
	}
	return ImportResult{
		CopiedCount:    copied,
		DeletedCount:   deleted,
		DetectedFilter: filter,
		Message:        msg,
	}, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// RenameFile renames oldPath to newName within the same directory.
// If newName omits an extension, the original file's extension is preserved.
func (a *App) RenameFile(oldPath string, newName string) (string, error) {
	if strings.TrimSpace(oldPath) == "" {
		return "", fmt.Errorf("empty file path")
	}
	cleanOld := filepath.Clean(oldPath)
	info, err := os.Stat(cleanOld)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("cannot rename a directory")
	}

	name := strings.TrimSpace(newName)
	if name == "" {
		return "", fmt.Errorf("new filename cannot be empty")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("filename cannot contain path separators")
	}
	if filepath.Ext(name) == "" {
		name += filepath.Ext(cleanOld)
	}
	newPath := filepath.Join(filepath.Dir(cleanOld), name)
	if strings.EqualFold(cleanOld, newPath) && cleanOld == newPath {
		return cleanOld, nil
	}
	if !strings.EqualFold(cleanOld, newPath) {
		if _, err := os.Stat(newPath); err == nil {
			return "", fmt.Errorf("file already exists: %s", name)
		}
	}
	if err := os.Rename(cleanOld, newPath); err != nil {
		return "", err
	}
	return newPath, nil
}

// ClearWorkDir deletes files inside dir and dir/r (matching aaadel.cmd).
func (a *App) ClearWorkDir(dir string) (ClearResult, error) {
	if strings.TrimSpace(dir) == "" {
		dir = filepath.Join(a.baseDir, "work")
	}
	deleted := 0
	targets := []string{dir, filepath.Join(dir, "r")}
	for _, target := range targets {
		entries, err := os.ReadDir(target)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if err := os.Remove(filepath.Join(target, entry.Name())); err == nil {
				deleted++
			}
		}
	}
	return ClearResult{
		DeletedCount: deleted,
		Message:      fmt.Sprintf("Deleted %d file(s).", deleted),
	}, nil
}
