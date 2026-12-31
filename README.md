# Focus Stack GUI

A Go + Wails v2 desktop GUI for Petteri Aimonen's [`focus-stack`](https://github.com/PetteriAimonen/focus-stack), designed for microscopy and macro focus-stacking workflows.

Companion repository to [LucasFoe/focus_stack](https://github.com/LucasFoe/focus_stack) (scripts, workflow notes, and examples).

## Features

- **Drag & Drop + Copy/Paste (`Ctrl+C` / `Ctrl+V`)**: Import image stacks or folders directly from Windows File Explorer, and copy/drag output images directly out to other applications.
  - Drag the image directly in **Fit** mode (or hold **Shift** / **Ctrl** while dragging when zoomed in) to drag the file out to Explorer, Photoshop, email, etc.
- **Automatic File Type Detection**: Automatically detects `*.tif`, `*.jpg`, `*.png`, or mixed image folders on startup, folder change, Refresh, and import.
- **Input & Output Previews**: Switch between `Output`, `Input` (with prev/next/scrubber), `3D View`, and `Depth Map` tabs with smooth zoom and pan.
- **Output Rename**: Rename output images directly from the preview toolbar (preserving the extension if omitted).
- **Microscopy Image Correction (Live Preview)**:
  - **Auto levels** (with gentle midtone gamma normalization computed after white balance)
  - **Auto WB** and interactive **Pick WB** eyedropper
  - **Exposure**, **Contrast**, **Highlights / Lichter**, **Gamma**, **Saturation**, **Warm/Cool**, and **Sharpen**
  - Before/after toggle and full-resolution **Save Copy**
- **Full Stack Settings**: Exposes alignment, merge consistency/denoise, depth map, 3D view, performance, and verbose logging flags.
- **Stack History (`history/`)**: Automatically archives input images, all output images, and full configuration (`stackOptions` + `corrections`) on stack completion, before clearing on drop/paste, and on exit (deduplicated when unchanged).
- **External Viewer Config**: Configure an optional external viewer executable and arguments in `focus-stack-gui.ini`.
- **Light / Dark / System Theme**: Follows Windows theme by default.

## Prerequisites

- [Go](https://go.dev/) 1.26+
- [Node.js](https://nodejs.org/) (for frontend build)
- [Wails CLI v2](https://wails.io/) (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- [`focus-stack.exe`](https://github.com/PetteriAimonen/focus-stack) and its DLL dependencies placed in the same folder as the built `focus-stack-gui.exe` (or parent directory during development)

## Build

```powershell
wails build -tags native_webview2loader
```

The built executable is written to `build/bin/focus-stack-gui.exe`.

## Live Development

```powershell
wails dev
```

## License

See [PetteriAimonen/focus-stack](https://github.com/PetteriAimonen/focus-stack) for the underlying focus-stacking engine license.
