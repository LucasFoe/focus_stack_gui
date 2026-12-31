# Focus Stack GUI

A Go + Wails v2 desktop GUI for Petteri Aimonen's [`focus-stack`](https://github.com/PetteriAimonen/focus-stack), designed for microscopy and macro focus-stacking workflows on Windows.

Companion repository to [LucasFoe/focus_stack](https://github.com/LucasFoe/focus_stack) (scripts, workflow notes, and examples).

> This repository contains **only** the GUI source code. It does not bundle `focus-stack.exe`, its DLLs, or any files from `PetteriAimonen/focus-stack`.

---

## Features

- **Drag & Drop + Copy/Paste (`Ctrl+C` / `Ctrl+V`)**: Import image stacks or folders directly from Windows File Explorer, and copy or drag output images out to other applications.
  - Drag the preview image directly in **Fit** mode (or hold **Shift** / **Ctrl** while dragging when zoomed in) to drag the file into Explorer, Photoshop, email, etc.
- **Automatic File Type Detection**: Automatically detects `*.tif`, `*.jpg`, `*.png`, or mixed image folders on startup, folder change, **Refresh**, and import.
- **Input & Output Previews**: Switch between `Output`, `Input` (with Prev/Next buttons and scrubber), `3D View`, and `Depth Map` tabs with smooth zoom and pan.
- **Rename Output Images**: Rename the active output image (`Output`, `3D View`, or `Depth Map`) directly from the preview toolbar (keeps the extension if omitted).
- **Microscopy Image Correction (Live Preview)**:
  - **Auto levels** (`0.5%–99.5%` luminance stretch after white balance + gentle midtone gamma normalization)
  - **Auto WB** and interactive **Pick WB** eyedropper
  - **Exposure**, **Contrast**, **Highlights / Lichter**, **Gamma**, **Saturation**, **Warm/Cool**, and **Sharpen**
  - Before/after toggle (`Corrected` / `Original`) and full-resolution **Save Copy**
- **Full Stack Settings**: Exposes alignment, merge consistency/denoise, depth map, 3D viewpoint, JPG quality, crop, save steps, threads, batch size, OpenCL, and verbose logging flags.
- **Stack History (`history/`)**: Automatically archives input images (`input/`), all output images, and full configuration (`stackOptions` + `corrections` in `entry.json`) on stack completion, before clearing on drop/paste, and on app exit (skips duplicate saves if nothing changed).
- **External Viewer Config**: Configure an optional external image viewer and parameters in `focus-stack-gui.ini`.
- **Light / Dark / System Theme**: Follows your Windows theme by default.

---

## Prerequisites

### Runtime (Windows)
- **Windows 10 or Windows 11**
- **Microsoft Edge WebView2 Runtime** (pre-installed on Windows 11; [download here](https://developer.microsoft.com/en-us/microsoft-edge/webview2/) if missing on Windows 10)
- **[`focus-stack.exe`](https://github.com/PetteriAimonen/focus-stack)** and its required DLL dependencies (download a release or build from the upstream repository)

### Build from Source
- **[Go](https://go.dev/)** `1.26+`
- **[Node.js](https://nodejs.org/)** (LTS recommended)
- **[Wails CLI v2](https://wails.io/)**:
  ```powershell
  go install github.com/wailsapp/wails/v2/cmd/wails@latest
  ```

---

## Installation & Build

1. **Clone this repository:**
   ```powershell
   git clone https://github.com/LucasFoe/focus_stack_gui.git
   cd focus_stack_gui
   ```

2. **Build the executable:**
   ```powershell
   wails build -tags native_webview2loader
   ```
   Wails automatically installs frontend dependencies (`frontend/node_modules`), builds the frontend, and outputs:
   ```text
   build/bin/focus-stack-gui.exe
   ```

3. **Place alongside `focus-stack.exe`:**
   Put `focus-stack-gui.exe` in the same folder as `focus-stack.exe` and its DLL files:
   ```text
   focus-stack/
   ├── focus-stack-gui.exe
   ├── focus-stack.exe
   ├── *.dll                   # OpenCV and image codec DLLs from focus-stack
   ├── focus-stack-gui.ini     # Auto-created on first run
   ├── work/                   # Default input image folder (auto-created on drop/import)
   │   └── r/                  # Default output folder (output.jpg, depthmap.png, etc.)
   └── history/                # Auto-created when archiving stacks
       └── YYYYMMDD-HHMMSS/
           ├── entry.json
           ├── input/          # Archived input images
           └── ...             # Archived output images, 3dview.png, depthmap.png
   ```
   *(During development, `focus-stack-gui.exe` also searches parent directories to locate `focus-stack.exe`.)*

---

## Quick Start

1. Launch `focus-stack-gui.exe`.
2. **Import images:** Drag & drop focus-bracketed images (`.tif`, `.jpg`, `.png`) or a folder onto the window — or copy files in File Explorer and press **`Ctrl+V`**.
   - With **Clear old images on drop** enabled (default), existing inputs, outputs, and `3dview.png` are automatically archived to `history/` before clearing.
3. **Run stacking:** Review settings (defaults match `aaatif.cmd` / `aaajpg.cmd`) and click **Run Stack**.
4. **Inspect & adjust:** Switch between `Output`, `Input`, `3D View`, and `Depth Map`. Tune **Image Correction** sliders with live preview and click **Save Copy** to write `<output>_corrected.jpg` (or `.png`).
5. **Export / reuse:**
   - Drag the image directly in **Fit** mode (or **`Shift`/`Ctrl` + drag** when zoomed in) into another app.
   - Click **Copy** (or press **`Ctrl+C`**) to copy the file to the Windows clipboard.
   - Click **Rename** to rename the displayed output image.
   - Click **Open File** to open in the default viewer or your configured external viewer.

---

## External Viewer Configuration (`focus-stack-gui.ini`)

`focus-stack-gui.ini` is created automatically next to `focus-stack.exe` on first launch (and can also be edited via the **Viewer** button in the preview toolbar):

```ini
[viewer]
; Optional path to an external image viewer executable.
; Leave empty to use the Windows default viewer.
external_viewer=C:\Program Files\IrfanView\i_view64.exe
; Optional command line parameters. Use {file} as placeholder for the image path.
; If {file} is omitted, the image path is appended at the end.
external_viewer_args=/one "{file}"
```

---

## Keyboard Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `Ctrl+C` | Copy the currently displayed image file to the clipboard (when no text is selected) |
| `Ctrl+V` | Paste image files/folders from the clipboard into the input folder |
| `Left` / `Right` | Previous / next input image (on the `Input` tab) |
| `+` / `-` / `0` | Zoom in / zoom out / fit to window |
| `F1` | Open / close the built-in Help guide |
| `Esc` | Close open modals or exit Pick WB mode |

---

## Live Development

```powershell
wails dev
```

---

## License & Upstream

- Focus stacking engine: [PetteriAimonen/focus-stack](https://github.com/PetteriAimonen/focus-stack)
- Companion scripts & examples: [LucasFoe/focus_stack](https://github.com/LucasFoe/focus_stack)
