import {
  GetAppInfo,
  ScanInputDir,
  PickInputDir,
  PickOutputFile,
  OpenPath,
  OpenConfigFile,
  GetViewerConfig,
  SaveViewerConfig,
  PickExternalViewer,
  DragFileOut,
  FileStat,
  GetCommandPreview,
  RunStack,
  CancelStack,
  QuitApp,
  ClearWorkDir,
  ImportDroppedFiles,
  ApplyImageCorrection,
  SampleWhiteBalance,
  ListHistory,
  DeleteHistoryEntry,
  OpenHistoryRoot,
  SetWindowTheme,
  RenameFile,
  CopyFileToClipboard,
  GetClipboardFiles,
} from '../wailsjs/go/main/App';
import { EventsOn, OnFileDrop } from '../wailsjs/runtime/runtime';

const $ = (id) => document.getElementById(id);

let appInfo = null;
let currentFilter = 'tif';
let activeTab = 'output';
let isRunning = false;
let inputFiles = [];
let selectedInputIndex = 0;
let correctedPreviewPath = '';
let showingOriginal = false;
let pickingWB = false;
let wbState = { active: false, gainR: 1, gainG: 1, gainB: 1, hex: '' };
let previewTimer = null;
let previewBusy = false;
let previewQueued = false;

// Zoom/pan state
let scale = 1;
let fitMode = true;
let panX = 0;
let panY = 0;
let dragging = false;
let dragStartX = 0;
let dragStartY = 0;
let pendingDragOut = null;

function formatBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function getOptions() {
  return {
    inputDir: $('input-dir').value.trim(),
    fileFilter: currentFilter,
    outputPath: $('output-path').value.trim(),
    enable3DView: $('enable-3dview').checked,
    view3DPath: $('view3d-path').value.trim(),
    view3DPoint: $('view3d-point').value.trim() || '1:1:1:2',
    enableDepth: $('enable-depth').checked,
    depthPath: $('depth-path').value.trim(),
    saveSteps: $('save-steps').checked,
    jpgQuality: parseInt($('jpg-quality').value, 10) || 95,
    noCrop: $('no-crop').checked,
    reference: $('reference').value.trim(),
    globalAlign: $('global-align').checked,
    fullResolutionAlign: $('full-res-align').checked,
    noWhitebalance: $('no-whitebalance').checked,
    noContrast: $('no-contrast').checked,
    noTransform: $('no-transform').checked,
    alignOnly: $('align-only').checked,
    alignKeepSize: $('align-keep-size').checked,
    noAlign: $('no-align').checked,
    consistency: parseInt($('consistency').value, 10) || 0,
    denoise: parseFloat($('denoise').value) || 0,
    depthThreshold: parseInt($('depth-threshold').value, 10) || 0,
    depthSmoothXY: parseInt($('depth-smooth-xy').value, 10) || 0,
    depthSmoothZ: parseInt($('depth-smooth-z').value, 10) || 0,
    removeBg: parseInt($('remove-bg').value, 10) || 0,
    haloRadius: parseInt($('halo-radius').value, 10) || 0,
    threads: parseInt($('threads').value, 10) || 0,
    batchSize: parseInt($('batch-size').value, 10) || 8,
    noOpenCL: $('no-opencl').checked,
    verbose: $('verbose').checked,
  };
}

function applyDefaults() {
  if (!appInfo) return;
  $('output-path').value = appInfo.defaultOutputPath;
  $('view3d-path').value = appInfo.default3DViewPath;
  $('depth-path').value = appInfo.defaultDepthPath;
  $('enable-3dview').checked = true;
  $('enable-depth').checked = true;
  $('consistency').value = 2;
  $('denoise').value = 2;
  $('depth-threshold').value = 110;
  $('halo-radius').value = 20;
  $('no-whitebalance').checked = true;
  $('verbose').checked = true;
  $('no-align').checked = false;
  $('no-contrast').checked = false;
  $('no-transform').checked = false;
  $('global-align').checked = false;
  $('full-res-align').checked = false;
  $('align-only').checked = false;
  $('align-keep-size').checked = false;
  $('reference').value = '';
  $('depth-smooth-xy').value = 20;
  $('depth-smooth-z').value = 40;
  $('remove-bg').value = 0;
  $('jpg-quality').value = 95;
  $('view3d-point').value = '1:1:1:2';
  $('no-crop').checked = false;
  $('save-steps').checked = false;
  $('threads').value = 0;
  $('batch-size').value = 8;
  $('no-opencl').checked = false;
  updateCommandPreview();
}

function appendLog(line) {
  const el = $('log-output');
  el.textContent += line + '\n';
  el.scrollTop = el.scrollHeight;
}

function setStatus(state) {
  const pill = $('status-pill');
  pill.className = 'status-pill ' + state;
  const labels = {
    idle: 'Idle',
    running: 'Running…',
    done: 'Done',
    error: 'Error',
    cancelled: 'Cancelled',
  };
  pill.textContent = labels[state] || state;
  isRunning = state === 'running';
  $('btn-run').disabled = isRunning;
  $('btn-cancel').disabled = !isRunning;
}

function setFilterPill(filter) {
  currentFilter = filter;
  document.querySelectorAll('#filter-pills .pill').forEach((b) => {
    b.classList.toggle('active', b.dataset.filter === currentFilter);
  });
}

function detectFilterFromFiles(files) {
  const kinds = new Set();
  for (const f of files) {
    const ext = (f.name.match(/\.[^.]+$/)?.[0] || '').toLowerCase();
    if (ext === '.tif' || ext === '.tiff') kinds.add('tif');
    else if (ext === '.jpg' || ext === '.jpeg') kinds.add('jpg');
    else if (ext === '.png') kinds.add('png');
    else kinds.add('all');
  }
  if (kinds.size === 1) return kinds.values().next().value;
  return 'all';
}

async function scanFiles(autoDetectFilter = false) {
  const dir = $('input-dir').value.trim();
  const list = $('file-list');
  try {
    let files = await ScanInputDir(dir, currentFilter);
    if (autoDetectFilter && (!files || files.length === 0) && currentFilter !== 'all') {
      const allFiles = await ScanInputDir(dir, 'all');
      if (allFiles && allFiles.length > 0) {
        setFilterPill(detectFilterFromFiles(allFiles));
        files = await ScanInputDir(dir, currentFilter);
      }
    }
    inputFiles = files || [];
    if (selectedInputIndex >= inputFiles.length) {
      selectedInputIndex = Math.max(0, inputFiles.length - 1);
    }
    $('file-count').textContent = `${inputFiles.length} file${inputFiles.length === 1 ? '' : 's'}`;
    if (inputFiles.length === 0) {
      list.innerHTML = '<li class="file-empty">No matching images in folder</li>';
    } else {
      list.innerHTML = inputFiles
        .map(
          (f, idx) =>
            `<li data-idx="${idx}" class="${activeTab === 'input' && idx === selectedInputIndex ? 'selected' : ''}" title="${f.path}"><span>${f.name}</span><span class="file-size">${formatBytes(f.size)}</span></li>`
        )
        .join('');
      list.querySelectorAll('li[data-idx]').forEach((li) => {
        li.addEventListener('click', () => {
          selectedInputIndex = parseInt(li.dataset.idx, 10) || 0;
          switchToTab('input');
        });
      });
    }
    updateInputNav();
    if (activeTab === 'input') {
      await refreshPreview();
    }
  } catch (err) {
    inputFiles = [];
    $('file-count').textContent = '0 files';
    list.innerHTML = `<li class="file-empty">${err}</li>`;
    updateInputNav();
  }
  updateCommandPreview();
}

function updateInputNav() {
  const nav = $('input-nav');
  nav.classList.toggle('hidden', activeTab !== 'input');
  const renameBtn = $('btn-rename-preview');
  if (renameBtn) renameBtn.classList.toggle('hidden', activeTab === 'input');
  const scrub = $('input-scrubber');
  const label = $('input-nav-label');
  const n = inputFiles.length;
  scrub.max = Math.max(0, n - 1);
  scrub.value = Math.min(selectedInputIndex, Math.max(0, n - 1));
  scrub.disabled = n <= 1;
  $('btn-input-prev').disabled = n <= 1 || selectedInputIndex <= 0;
  $('btn-input-next').disabled = n <= 1 || selectedInputIndex >= n - 1;
  if (n === 0) {
    label.textContent = '0 / 0';
  } else {
    const f = inputFiles[selectedInputIndex];
    label.textContent = `${selectedInputIndex + 1} / ${n} — ${f.name}`;
    label.title = f.path;
  }
  document.querySelectorAll('#file-list li[data-idx]').forEach((li) => {
    li.classList.toggle('selected', activeTab === 'input' && parseInt(li.dataset.idx, 10) === selectedInputIndex);
  });
}

function switchToTab(tab) {
  activeTab = tab;
  document.querySelectorAll('#preview-tabs .tab').forEach((b) => {
    b.classList.toggle('active', b.dataset.tab === tab);
  });
  updateInputNav();
  refreshPreview();
}

let cmdTimer = null;
function updateCommandPreview() {
  clearTimeout(cmdTimer);
  cmdTimer = setTimeout(async () => {
    try {
      const cmd = await GetCommandPreview(getOptions());
      $('cmd-preview').textContent = cmd;
    } catch (_) {}
  }, 100);
}

function activePreviewPath() {
  if (activeTab === 'output') {
    if (correctedPreviewPath && !showingOriginal) return correctedPreviewPath;
    return $('output-path').value.trim();
  }
  if (activeTab === 'input') {
    return inputFiles[selectedInputIndex] ? inputFiles[selectedInputIndex].path : '';
  }
  if (activeTab === 'view3d') return $('view3d-path').value.trim();
  return $('depth-path').value.trim();
}

function getCorrectionOptions() {
  return {
    enabled: true,
    autoLevels: $('corr-auto-levels').checked,
    autoWB: $('corr-auto-wb').checked,
    usePickedWB: wbState.active,
    wbGainR: wbState.gainR,
    wbGainG: wbState.gainG,
    wbGainB: wbState.gainB,
    exposure: parseFloat($('corr-exposure').value) || 0,
    contrast: parseFloat($('corr-contrast').value) || 0,
    highlights: parseFloat($('corr-highlights').value) || 0,
    gamma: parseFloat($('corr-gamma').value) || 1.0,
    saturation: parseFloat($('corr-saturation').value) || 0,
    temperature: parseFloat($('corr-temp').value) || 0,
    sharpen: parseFloat($('corr-sharpen').value) || 0,
    autoOnFinish: $('corr-auto-finish').checked,
  };
}

function syncCorrectionLabels() {
  $('lbl-exposure').textContent = $('corr-exposure').value;
  $('lbl-contrast').textContent = $('corr-contrast').value;
  $('lbl-highlights').textContent = $('corr-highlights').value;
  $('lbl-gamma').textContent = parseFloat($('corr-gamma').value).toFixed(2);
  $('lbl-saturation').textContent = $('corr-saturation').value;
  $('lbl-temp').textContent = $('corr-temp').value;
  $('lbl-sharpen').textContent = $('corr-sharpen').value;
}

function setPickingWB(on, errorMsg = '') {
  pickingWB = on;
  $('btn-pick-wb').classList.toggle('active', on);
  $('viewer').classList.toggle('picking-wb', on);
  const status = $('wb-status');
  if (errorMsg) {
    status.textContent = errorMsg;
    status.classList.add('wb-error');
    return;
  }
  status.classList.remove('wb-error');
  if (on) {
    status.textContent = 'Click a neutral spot…';
  } else if (wbState.active) {
    status.textContent = wbState.hex;
  } else {
    status.textContent = 'No spot picked';
  }
}

function clearPickedWB(refresh = true) {
  wbState = { active: false, gainR: 1, gainG: 1, gainB: 1, hex: '' };
  $('wb-swatch').classList.add('hidden');
  $('btn-clear-wb').classList.add('hidden');
  setPickingWB(false);
  saveCorrections();
  if (refresh) scheduleCorrectionPreview();
}

const CORR_KEY = 'focusstack-corrections';

function saveCorrections() {
  try {
    const data = {
      ...getCorrectionOptions(),
      wbHex: wbState.hex,
    };
    localStorage.setItem(CORR_KEY, JSON.stringify(data));
  } catch (_) {}
}

function loadCorrections() {
  try {
    const raw = localStorage.getItem(CORR_KEY);
    if (!raw) return false;
    const d = JSON.parse(raw);
    $('corr-auto-levels').checked = Boolean(d.autoLevels);
    $('corr-auto-wb').checked = Boolean(d.autoWB);
    $('corr-exposure').value = d.exposure ?? 0;
    $('corr-contrast').value = d.contrast ?? 0;
    $('corr-highlights').value = d.highlights ?? 0;
    $('corr-gamma').value = d.gamma ?? 1.0;
    $('corr-saturation').value = d.saturation ?? 0;
    $('corr-temp').value = d.temperature ?? 0;
    $('corr-sharpen').value = d.sharpen ?? 0;
    $('corr-auto-finish').checked = Boolean(d.autoOnFinish);
    if (d.usePickedWB && d.wbGainR > 0 && d.wbGainG > 0 && d.wbGainB > 0) {
      wbState = {
        active: true,
        gainR: d.wbGainR,
        gainG: d.wbGainG,
        gainB: d.wbGainB,
        hex: d.wbHex || '#808080',
      };
      $('wb-swatch').style.backgroundColor = wbState.hex;
      $('wb-swatch').classList.remove('hidden');
      $('btn-clear-wb').classList.remove('hidden');
      $('wb-status').textContent = wbState.hex;
    }
    syncCorrectionLabels();
    return true;
  } catch (_) {
    return false;
  }
}

function hasActiveCorrections() {
  const c = getCorrectionOptions();
  return c.autoLevels || c.autoWB || c.usePickedWB ||
    c.exposure !== 0 || c.contrast !== 0 || c.highlights !== 0 ||
    c.gamma !== 1.0 || c.saturation !== 0 || c.temperature !== 0 || c.sharpen !== 0;
}

function resetCorrections() {
  $('corr-auto-levels').checked = false;
  $('corr-auto-wb').checked = false;
  $('corr-exposure').value = 0;
  $('corr-contrast').value = 0;
  $('corr-highlights').value = 0;
  $('corr-gamma').value = 1.0;
  $('corr-saturation').value = 0;
  $('corr-temp').value = 0;
  $('corr-sharpen').value = 0;
  clearPickedWB(false);
  correctedPreviewPath = '';
  showingOriginal = false;
  $('btn-compare').classList.add('hidden');
  syncCorrectionLabels();
  saveCorrections();
  refreshPreview();
}

function scheduleCorrectionPreview() {
  saveCorrections();
  clearTimeout(previewTimer);
  previewTimer = setTimeout(() => {
    runCorrectionPreview();
  }, 110);
}

async function runCorrectionPreview() {
  const src = $('output-path').value.trim();
  if (!src) return;
  if (previewBusy) {
    previewQueued = true;
    return;
  }
  previewBusy = true;
  try {
    const out = await ApplyImageCorrection(src, getCorrectionOptions(), false, parseInt($('jpg-quality').value, 10) || 95);
    correctedPreviewPath = out === src ? '' : out;
    showingOriginal = false;
    $('btn-compare').classList.toggle('hidden', !correctedPreviewPath);
    $('btn-compare').textContent = 'Corrected';
    if (activeTab !== 'output') {
      activeTab = 'output';
      document.querySelectorAll('#preview-tabs .tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === 'output'));
      updateInputNav();
    }
    await refreshPreviewPreserveView();
  } catch (err) {
    appendLog(`ERROR: ${err}`);
  } finally {
    previewBusy = false;
    if (previewQueued) {
      previewQueued = false;
      runCorrectionPreview();
    }
  }
}

async function refreshPreviewPreserveView() {
  const p = activePreviewPath();
  const img = $('viewer-img');
  const empty = $('viewer-empty');
  if (!p) return;
  try {
    const st = await FileStat(p);
    if (!st || !st.exists) return;
    const prevFit = fitMode;
    const url = `/local-image?path=${encodeURIComponent(p)}&t=${Date.now()}`;
    img.onload = () => {
      empty.classList.add('hidden');
      img.classList.remove('hidden');
      if (prevFit) {
        fitImage();
      } else {
        applyTransform();
      }
    };
    img.onerror = () => {
      img.classList.add('hidden');
      empty.classList.remove('hidden');
      empty.textContent = `Unable to preview ${p} (use Open File).`;
    };
    img.src = url;
  } catch (_) {}
}

async function saveCorrectedCopy() {
  const src = $('output-path').value.trim();
  if (!src) return;
  try {
    const out = await ApplyImageCorrection(src, getCorrectionOptions(), true, parseInt($('jpg-quality').value, 10) || 95);
    appendLog(`Saved corrected image: ${out}`);
    correctedPreviewPath = out;
    showingOriginal = false;
    $('btn-compare').classList.remove('hidden');
    $('btn-compare').textContent = 'Corrected';
    await refreshPreview();
  } catch (err) {
    appendLog(`ERROR: ${err}`);
  }
}

function applyTransform() {
  const img = $('viewer-img');
  img.style.transform = `translate(${panX}px, ${panY}px) scale(${scale})`;
  $('zoom-label').textContent = fitMode ? 'Fit' : `${Math.round(scale * 100)}%`;
}

function fitImage() {
  const viewer = $('viewer');
  const img = $('viewer-img');
  if (!img.naturalWidth || !img.naturalHeight) return;
  const vw = viewer.clientWidth - 16;
  const vh = viewer.clientHeight - 16;
  scale = Math.min(vw / img.naturalWidth, vh / img.naturalHeight, 1);
  panX = 0;
  panY = 0;
  fitMode = true;
  applyTransform();
}

async function refreshPreview() {
  const p = activePreviewPath();
  const img = $('viewer-img');
  const empty = $('viewer-empty');
  if (!p) {
    img.classList.add('hidden');
    empty.classList.remove('hidden');
    if (activeTab === 'input') {
      const label = currentFilter === 'all' ? 'All' : `*.${currentFilter}`;
      empty.textContent = `No matching input images found (filter: ${label}).`;
    } else {
      empty.textContent = 'No path configured for this tab.';
    }
    return;
  }
  try {
    const st = await FileStat(p);
    if (!st || !st.exists) {
      img.classList.add('hidden');
      empty.classList.remove('hidden');
      if (activeTab === 'depth' && !$('enable-depth').checked) {
        empty.textContent = "Depth map is disabled — check 'Depth map' under Output and click Run Stack.";
      } else if (activeTab === 'depth') {
        empty.textContent = `Depth map not generated yet (${p}). Click Run Stack to generate it.`;
      } else {
        empty.textContent = `File not found: ${p}`;
      }
      return;
    }
    const url = `/local-image?path=${encodeURIComponent(p)}&t=${Date.now()}`;
    img.onload = () => {
      empty.classList.add('hidden');
      img.classList.remove('hidden');
      fitImage();
    };
    img.onerror = () => {
      img.classList.add('hidden');
      empty.classList.remove('hidden');
      empty.textContent = `Unable to preview ${p} (use Open File).`;
    };
    img.src = url;
  } catch (err) {
    img.classList.add('hidden');
    empty.classList.remove('hidden');
    empty.textContent = String(err);
  }
}

const THEME_KEY = 'focusstack-theme';
const prefersDark = window.matchMedia('(prefers-color-scheme: dark)');

function applyTheme(mode) {
  const valid = mode === 'light' || mode === 'dark' ? mode : 'system';
  const resolved = valid === 'system' ? (prefersDark.matches ? 'dark' : 'light') : valid;
  document.documentElement.setAttribute('data-theme', resolved);
  $('theme-select').value = valid;
  try {
    localStorage.setItem(THEME_KEY, valid);
  } catch (_) {}
  try {
    SetWindowTheme(valid);
  } catch (_) {}
}

function initTheme() {
  let saved = 'system';
  try {
    saved = localStorage.getItem(THEME_KEY) || 'system';
  } catch (_) {}
  applyTheme(saved);
  $('theme-select').addEventListener('change', (e) => applyTheme(e.target.value));
  prefersDark.addEventListener('change', () => {
    if ($('theme-select').value === 'system') {
      applyTheme('system');
    }
  });
}

async function init() {
  initTheme();
  appInfo = await GetAppInfo();
  if (appInfo.externalViewer) {
    $('btn-open-preview').title = `Open with ${appInfo.externalViewer}`;
  } else {
    $('btn-open-preview').title = 'Open with default viewer (configure external_viewer in focus-stack-gui.ini)';
  }
  $('version-badge').textContent = appInfo.exeFound
    ? appInfo.version || appInfo.exePath
    : `Missing focus-stack.exe (expected ${appInfo.exePath})`;
  if (!appInfo.exeFound) {
    appendLog(`WARNING: focus-stack.exe not found at ${appInfo.exePath}`);
  }

  $('input-dir').value = appInfo.defaultInputDir;
  applyDefaults();
  const loadedCorr = loadCorrections();
  await scanFiles(true);
  if (loadedCorr && hasActiveCorrections()) {
    await runCorrectionPreview();
  } else {
    await refreshPreview();
  }

  // Events from Go backend
  EventsOn('log', (line) => appendLog(line));
  EventsOn('state', (state) => setStatus(state));
  EventsOn('complete', async (res) => {
    if (res.success) {
      correctedPreviewPath = '';
      showingOriginal = false;
      $('btn-compare').classList.add('hidden');
      if ($('corr-auto-finish').checked) {
        await runCorrectionPreview();
      } else {
        await refreshPreview();
      }
    }
  });

  // Native OS file drag-and-drop
  const dropOverlay = $('drop-overlay');
  const updateDropHint = () => {
    $('drop-overlay-hint').textContent = $('clear-on-drop').checked
      ? 'Old images in input folder and r/ will be cleared first'
      : 'Dropped images will be added to the input folder';
  };
  updateDropHint();
  $('clear-on-drop').addEventListener('change', updateDropHint);

  let dragDepth = 0;
  window.addEventListener('dragenter', (e) => {
    if (e.dataTransfer && Array.from(e.dataTransfer.types || []).includes('Files')) {
      dragDepth++;
      updateDropHint();
      dropOverlay.classList.remove('hidden');
    }
  });
  window.addEventListener('dragleave', () => {
    dragDepth = Math.max(0, dragDepth - 1);
    if (dragDepth === 0) dropOverlay.classList.add('hidden');
  });
  window.addEventListener('drop', () => {
    dragDepth = 0;
    dropOverlay.classList.add('hidden');
  });

  const importPaths = async (paths) => {
    if (isRunning) {
      appendLog('Cannot import images while focus-stack is running.');
      return;
    }
    if (!paths || paths.length === 0) return;
    try {
      const clearFirst = $('clear-on-drop').checked;
      const res = await ImportDroppedFiles(paths, $('input-dir').value.trim(), clearFirst);
      appendLog(res.message);
      if (res.detectedFilter) {
        setFilterPill(res.detectedFilter);
      }
      await scanFiles();
      if (res.deletedCount > 0) {
        correctedPreviewPath = '';
        showingOriginal = false;
        $('btn-compare').classList.add('hidden');
        await refreshPreview();
      }
    } catch (err) {
      appendLog(`ERROR: ${err}`);
    }
  };

  OnFileDrop(async (_x, _y, paths) => {
    dragDepth = 0;
    dropOverlay.classList.add('hidden');
    await importPaths(paths);
  }, true);

  // Wire UI listeners
  document.querySelectorAll('#filter-pills .pill').forEach((btn) => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('#filter-pills .pill').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      currentFilter = btn.dataset.filter;
      scanFiles(false);
    });
  });

  document.querySelectorAll('#preview-tabs .tab').forEach((btn) => {
    btn.addEventListener('click', () => {
      switchToTab(btn.dataset.tab);
    });
  });

  const stepInput = (delta) => {
    if (inputFiles.length === 0) return;
    const next = Math.max(0, Math.min(inputFiles.length - 1, selectedInputIndex + delta));
    if (next === selectedInputIndex) return;
    selectedInputIndex = next;
    updateInputNav();
    refreshPreviewPreserveView();
  };
  $('btn-input-prev').addEventListener('click', () => stepInput(-1));
  $('btn-input-next').addEventListener('click', () => stepInput(1));
  $('input-scrubber').addEventListener('input', (e) => {
    selectedInputIndex = parseInt(e.target.value, 10) || 0;
    updateInputNav();
    refreshPreviewPreserveView();
  });

  document.querySelectorAll('.sidebar input').forEach((el) => {
    el.addEventListener('change', updateCommandPreview);
    el.addEventListener('input', updateCommandPreview);
  });

  $('input-dir').addEventListener('change', () => scanFiles(true));
  $('btn-refresh').addEventListener('click', () => scanFiles(true));
  $('btn-reset-defaults').addEventListener('click', applyDefaults);

  $('btn-browse-input').addEventListener('click', async () => {
    const dir = await PickInputDir($('input-dir').value.trim());
    if (dir) {
      $('input-dir').value = dir;
      scanFiles(true);
    }
  });

  $('btn-browse-output').addEventListener('click', async () => {
    const p = await PickOutputFile($('output-path').value.trim());
    if (p) {
      $('output-path').value = p;
      updateCommandPreview();
    }
  });

  $('btn-open-input').addEventListener('click', () => OpenPath($('input-dir').value.trim()).catch((e) => appendLog(`ERROR: ${e}`)));
  $('btn-open-output-dir').addEventListener('click', () => {
    const p = $('output-path').value.trim();
    const dir = p.replace(/[\\/][^\\/]+$/, '');
    OpenPath(dir).catch((e) => appendLog(`ERROR: ${e}`));
  });
  const copyActiveImage = async () => {
    const p = activePreviewPath();
    if (!p) {
      appendLog('No image to copy.');
      return;
    }
    try {
      await CopyFileToClipboard(p);
      appendLog(`Copied file to clipboard: ${p}`);
      const btn = $('btn-copy-preview');
      const prev = btn.textContent;
      btn.textContent = 'Copied';
      setTimeout(() => { btn.textContent = prev; }, 1200);
    } catch (err) {
      appendLog(`ERROR: ${err}`);
    }
  };
  $('btn-copy-preview').addEventListener('click', copyActiveImage);
  $('btn-open-preview').addEventListener('click', () => OpenPath(activePreviewPath()).catch((e) => appendLog(`ERROR: ${e}`)));

  // Rename output image modal
  let renameTargetPath = '';
  const openRenameModal = async () => {
    if (activeTab === 'input') return;
    const p = activePreviewPath();
    if (!p) {
      appendLog('No output image to rename.');
      return;
    }
    const st = await FileStat(p).catch(() => null);
    if (!st || !st.exists) {
      appendLog(`File not found: ${p}`);
      return;
    }
    renameTargetPath = p;
    const base = p.split(/[\\/]/).pop() || p;
    $('rename-current').textContent = p;
    $('rename-input').value = base;
    $('rename-error').textContent = '';
    $('rename-error').classList.add('hidden');
    $('rename-modal').classList.remove('hidden');
    const input = $('rename-input');
    input.focus();
    const dot = base.lastIndexOf('.');
    input.setSelectionRange(0, dot > 0 ? dot : base.length);
  };
  const submitRename = async () => {
    const newName = $('rename-input').value.trim();
    if (!newName) {
      $('rename-error').textContent = 'Filename cannot be empty.';
      $('rename-error').classList.remove('hidden');
      return;
    }
    try {
      const oldPath = renameTargetPath;
      const newPath = await RenameFile(oldPath, newName);
      if (activeTab === 'output') {
        if (correctedPreviewPath && oldPath === correctedPreviewPath && !showingOriginal) {
          correctedPreviewPath = newPath;
        } else {
          $('output-path').value = newPath;
        }
      } else if (activeTab === 'view3d') {
        $('view3d-path').value = newPath;
      } else if (activeTab === 'depth') {
        $('depth-path').value = newPath;
      }
      $('rename-modal').classList.add('hidden');
      appendLog(`Renamed to: ${newPath}`);
      updateCommandPreview();
      await refreshPreviewPreserveView();
    } catch (err) {
      $('rename-error').textContent = String(err);
      $('rename-error').classList.remove('hidden');
    }
  };
  $('btn-rename-preview').addEventListener('click', openRenameModal);
  $('btn-rename-cancel').addEventListener('click', () => $('rename-modal').classList.add('hidden'));
  $('btn-rename-save').addEventListener('click', submitRename);
  $('rename-input').addEventListener('keydown', (e) => {
    if (e.key === 'Enter') {
      e.preventDefault();
      submitRename();
    }
  });
  $('rename-modal').addEventListener('click', (e) => {
    if (e.target === $('rename-modal')) $('rename-modal').classList.add('hidden');
  });

  // External viewer configuration modal
  const openViewerModal = async () => {
    try {
      const cfg = await GetViewerConfig();
      $('viewer-path').value = cfg.path || '';
      $('viewer-args').value = cfg.args || '';
    } catch (_) {}
    $('viewer-modal').classList.remove('hidden');
  };
  $('btn-viewer-cfg').addEventListener('click', openViewerModal);
  $('btn-viewer-cancel').addEventListener('click', () => $('viewer-modal').classList.add('hidden'));
  $('viewer-modal').addEventListener('click', (e) => {
    if (e.target === $('viewer-modal')) $('viewer-modal').classList.add('hidden');
  });
  $('btn-viewer-browse').addEventListener('click', async () => {
    try {
      const p = await PickExternalViewer($('viewer-path').value.trim());
      if (p) $('viewer-path').value = p;
    } catch (e) {
      appendLog(`ERROR: ${e}`);
    }
  });
  $('btn-viewer-clear').addEventListener('click', () => {
    $('viewer-path').value = '';
    $('viewer-args').value = '';
  });
  $('btn-viewer-edit-ini').addEventListener('click', () => {
    OpenConfigFile().catch((e) => appendLog(`ERROR: ${e}`));
  });
  $('btn-viewer-save').addEventListener('click', async () => {
    const vp = $('viewer-path').value.trim();
    const va = $('viewer-args').value.trim();
    try {
      await SaveViewerConfig(vp, va);
      $('btn-open-preview').title = vp
        ? `Open with ${vp}${va ? ` ${va}` : ''}`
        : 'Open with default viewer (click Viewer to configure)';
      appendLog(vp ? `Saved external viewer: ${vp}${va ? ` (${va})` : ''}` : 'Cleared external viewer (using Windows default).');
      $('viewer-modal').classList.add('hidden');
    } catch (e) {
      appendLog(`ERROR: ${e}`);
    }
  });

  // Image correction controls (immediate live preview)
  ['corr-exposure', 'corr-contrast', 'corr-highlights', 'corr-gamma', 'corr-saturation', 'corr-temp', 'corr-sharpen'].forEach((id) => {
    $(id).addEventListener('input', () => {
      syncCorrectionLabels();
      scheduleCorrectionPreview();
    });
  });
  ['corr-auto-levels', 'corr-auto-wb'].forEach((id) => {
    $(id).addEventListener('change', () => {
      if (id === 'corr-auto-wb' && $('corr-auto-wb').checked && wbState.active) {
        clearPickedWB(false);
      }
      scheduleCorrectionPreview();
    });
  });
  $('corr-auto-finish').addEventListener('change', saveCorrections);
  $('btn-pick-wb').addEventListener('click', () => {
    if (activeTab !== 'output') {
      activeTab = 'output';
      document.querySelectorAll('#preview-tabs .tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === 'output'));
      refreshPreview();
    }
    setPickingWB(!pickingWB);
  });
  $('btn-clear-wb').addEventListener('click', () => clearPickedWB(true));
  $('btn-corr-reset').addEventListener('click', resetCorrections);
  $('btn-corr-save').addEventListener('click', saveCorrectedCopy);
  $('btn-compare').addEventListener('click', () => {
    showingOriginal = !showingOriginal;
    $('btn-compare').textContent = showingOriginal ? 'Original' : 'Corrected';
    refreshPreviewPreserveView();
  });
  syncCorrectionLabels();

  $('btn-run').addEventListener('click', async () => {
    try {
      await RunStack(getOptions());
    } catch (err) {
      appendLog(`ERROR: ${err}`);
      setStatus('error');
    }
  });

  $('btn-cancel').addEventListener('click', () => CancelStack());
  $('btn-exit').addEventListener('click', () => QuitApp());
  $('btn-clear-log').addEventListener('click', () => { $('log-output').textContent = ''; });

  $('btn-copy-cmd').addEventListener('click', async () => {
    try {
      await navigator.clipboard.writeText($('cmd-preview').textContent);
      $('btn-copy-cmd').textContent = 'Copied';
      setTimeout(() => { $('btn-copy-cmd').textContent = 'Copy'; }, 1200);
    } catch (_) {}
  });

  // Clear work confirmation modal
  $('btn-clear-work').addEventListener('click', () => {
    const dir = $('input-dir').value.trim();
    $('confirm-text').innerHTML = `This permanently deletes all files in <code>${dir}</code> and its <code>r/</code> subfolder.`;
    $('confirm-modal').classList.remove('hidden');
  });
  $('btn-confirm-cancel').addEventListener('click', () => $('confirm-modal').classList.add('hidden'));
  $('btn-confirm-delete').addEventListener('click', async () => {
    $('confirm-modal').classList.add('hidden');
    try {
      const res = await ClearWorkDir($('input-dir').value.trim());
      appendLog(res.message);
      await scanFiles();
      await refreshPreview();
    } catch (err) {
      appendLog(`ERROR: ${err}`);
    }
  });

  // Zoom / Pan viewer
  const viewer = $('viewer');
  viewer.addEventListener('wheel', (e) => {
    e.preventDefault();
    const img = $('viewer-img');
    if (img.classList.contains('hidden')) return;
    const factor = e.deltaY < 0 ? 1.15 : 1 / 1.15;
    scale = Math.max(0.05, Math.min(12, scale * factor));
    fitMode = false;
    applyTransform();
  });
  viewer.addEventListener('mousedown', async (e) => {
    if (pickingWB) {
      e.preventDefault();
      e.stopPropagation();
      const img = $('viewer-img');
      if (img.classList.contains('hidden')) {
        setPickingWB(false, 'No output image loaded yet.');
        return;
      }
      const rect = img.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) return;
      const normX = (e.clientX - rect.left) / rect.width;
      const normY = (e.clientY - rect.top) / rect.height;
      if (normX < 0 || normX > 1 || normY < 0 || normY > 1) return;
      const src = $('output-path').value.trim();
      try {
        const res = await SampleWhiteBalance(src, normX, normY);
        wbState = { active: true, gainR: res.gainR, gainG: res.gainG, gainB: res.gainB, hex: res.hex };
        $('corr-auto-wb').checked = false;
        $('wb-swatch').style.backgroundColor = res.hex;
        $('wb-swatch').classList.remove('hidden');
        $('btn-clear-wb').classList.remove('hidden');
        appendLog(`WB picked RGB(${res.r}, ${res.g}, ${res.b}) ${res.hex} → gains R:${res.gainR.toFixed(2)} G:${res.gainG.toFixed(2)} B:${res.gainB.toFixed(2)}`);
        setPickingWB(false);
        saveCorrections();
        await runCorrectionPreview();
      } catch (err) {
        const msg = String(err);
        appendLog(`WB ERROR: ${msg}`);
        // Stay in picking mode so the user can immediately click another spot.
        setPickingWB(true, msg);
      }
      return;
    }
    const img = $('viewer-img');
    if (e.button === 0 && !img.classList.contains('hidden') && (fitMode || e.shiftKey || e.ctrlKey)) {
      const p = activePreviewPath();
      if (p) {
        e.preventDefault();
        pendingDragOut = { path: p, startX: e.clientX, startY: e.clientY };
        return;
      }
    }
    dragging = true;
    dragStartX = e.clientX - panX;
    dragStartY = e.clientY - panY;
  });
  window.addEventListener('mousemove', (e) => {
    if (pendingDragOut) {
      const dx = e.clientX - pendingDragOut.startX;
      const dy = e.clientY - pendingDragOut.startY;
      if (dx * dx + dy * dy >= 25) {
        const p = pendingDragOut.path;
        pendingDragOut = null;
        DragFileOut(p).catch((err) => appendLog(`ERROR: ${err}`));
      }
      return;
    }
    if (!dragging) return;
    panX = e.clientX - dragStartX;
    panY = e.clientY - dragStartY;
    applyTransform();
  });
  window.addEventListener('mouseup', () => {
    dragging = false;
    pendingDragOut = null;
  });
  window.addEventListener('resize', () => { if (fitMode) fitImage(); });

  const zoomBy = (factor) => {
    const img = $('viewer-img');
    if (img.classList.contains('hidden')) return;
    scale = Math.max(0.05, Math.min(12, scale * factor));
    fitMode = false;
    applyTransform();
  };

  $('btn-zoom-in').addEventListener('click', () => zoomBy(1.25));
  $('btn-zoom-out').addEventListener('click', () => zoomBy(1 / 1.25));
  $('btn-zoom-fit').addEventListener('click', fitImage);
  $('btn-zoom-100').addEventListener('click', () => {
    scale = 1;
    panX = 0;
    panY = 0;
    fitMode = false;
    applyTransform();
  });

  const renderHistory = async () => {
    const list = $('history-list');
    try {
      const items = await ListHistory();
      if (!items || items.length === 0) {
        list.innerHTML = '<div class="file-empty">No history entries yet. Completed stacks are saved automatically in <code>history/</code>.</div>';
        return;
      }
      list.innerHTML = items.map((item) => {
        const thumbUrl = item.outputFile
          ? `/local-image?path=${encodeURIComponent(item.outputFile)}&t=${Date.now()}`
          : '';
        const range = item.firstFile
          ? (item.firstFile === item.lastFile ? item.firstFile : `${item.firstFile} … ${item.lastFile}`)
          : '';
        const dur = item.durationMs ? `${(item.durationMs / 1000).toFixed(1)}s` : '';
        const outCount = item.outputFiles ? item.outputFiles.length : (item.outputFile ? 1 : 0);
        const parts = [`${item.fileCount} input(s)`];
        if (outCount) parts.push(`${outCount} output(s)`);
        if (dur) parts.push(dur);
        if (item.sizeBytes) parts.push(formatBytes(item.sizeBytes));
        return `
          <div class="history-item" data-id="${item.id}">
            ${thumbUrl ? `<img class="history-thumb" src="${thumbUrl}" alt="${item.id}" />` : `<div class="history-thumb"></div>`}
            <div class="history-meta">
              <div class="history-title">${item.timestamp}</div>
              <div class="history-sub">${parts.join(' • ')}</div>
              <div class="history-sub" title="${range}">${range}</div>
            </div>
            <div class="history-actions">
              <button class="btn btn-small btn-primary" data-action="load" data-id="${item.id}" ${item.outputFile ? '' : 'disabled'}>Load</button>
              <button class="btn btn-small" data-action="open" data-id="${item.id}">Folder</button>
              <button class="btn btn-small btn-danger-outline" data-action="delete" data-id="${item.id}">Remove</button>
            </div>
          </div>`;
      }).join('');

      list.querySelectorAll('button[data-action]').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const id = btn.dataset.id;
          const action = btn.dataset.action;
          const item = items.find((i) => i.id === id);
          if (!item) return;
          if (action === 'load') {
            if (item.stackOptions) {
              const o = item.stackOptions;
              if (o.fileFilter) setFilterPill(o.fileFilter);
              $('enable-3dview').checked = Boolean(o.enable3DView);
              $('view3d-point').value = o.view3DPoint || '1:1:1:2';
              $('enable-depth').checked = Boolean(o.enableDepth);
              $('save-steps').checked = Boolean(o.saveSteps);
              $('jpg-quality').value = o.jpgQuality || 95;
              $('no-crop').checked = Boolean(o.noCrop);
              $('reference').value = o.reference || '';
              $('global-align').checked = Boolean(o.globalAlign);
              $('full-res-align').checked = Boolean(o.fullResolutionAlign);
              $('no-whitebalance').checked = Boolean(o.noWhitebalance);
              $('no-contrast').checked = Boolean(o.noContrast);
              $('no-transform').checked = Boolean(o.noTransform);
              $('align-only').checked = Boolean(o.alignOnly);
              $('align-keep-size').checked = Boolean(o.alignKeepSize);
              $('no-align').checked = Boolean(o.noAlign);
              $('consistency').value = o.consistency ?? 2;
              $('denoise').value = o.denoise ?? 2;
              $('depth-threshold').value = o.depthThreshold ?? 110;
              $('depth-smooth-xy').value = o.depthSmoothXY ?? 20;
              $('depth-smooth-z').value = o.depthSmoothZ ?? 40;
              $('remove-bg').value = o.removeBg ?? 0;
              $('halo-radius').value = o.haloRadius ?? 20;
              $('threads').value = o.threads ?? 0;
              $('batch-size').value = o.batchSize ?? 8;
              $('no-opencl').checked = Boolean(o.noOpenCL);
              $('verbose').checked = Boolean(o.verbose);
            }
            if (item.corrections) {
              const c = item.corrections;
              $('corr-auto-levels').checked = Boolean(c.autoLevels);
              $('corr-auto-wb').checked = Boolean(c.autoWB);
              $('corr-exposure').value = c.exposure ?? 0;
              $('corr-contrast').value = c.contrast ?? 0;
              $('corr-highlights').value = c.highlights ?? 0;
              $('corr-gamma').value = c.gamma ?? 1.0;
              $('corr-saturation').value = c.saturation ?? 0;
              $('corr-temp').value = c.temperature ?? 0;
              $('corr-sharpen').value = c.sharpen ?? 0;
              $('corr-auto-finish').checked = Boolean(c.autoOnFinish);
              if (c.usePickedWB && c.wbGainR > 0 && c.wbGainG > 0 && c.wbGainB > 0) {
                wbState = { active: true, gainR: c.wbGainR, gainG: c.wbGainG, gainB: c.wbGainB, hex: wbState.hex || '#808080' };
                $('wb-swatch').style.backgroundColor = wbState.hex;
                $('wb-swatch').classList.remove('hidden');
                $('btn-clear-wb').classList.remove('hidden');
                $('wb-status').textContent = wbState.hex;
              } else {
                clearPickedWB(false);
              }
              syncCorrectionLabels();
              saveCorrections();
            }
            if (item.outputFile) $('output-path').value = item.outputFile;
            if (item.view3DFile) $('view3d-path').value = item.view3DFile;
            if (item.depthFile) $('depth-path').value = item.depthFile;
            correctedPreviewPath = '';
            showingOriginal = false;
            $('btn-compare').classList.add('hidden');
            activeTab = 'output';
            document.querySelectorAll('#preview-tabs .tab').forEach((b) => b.classList.toggle('active', b.dataset.tab === 'output'));
            updateInputNav();
            updateCommandPreview();
            $('history-modal').classList.add('hidden');
            if (hasActiveCorrections()) {
              await runCorrectionPreview();
            } else {
              await refreshPreview();
            }
            appendLog(`Loaded history entry ${item.timestamp}`);
          } else if (action === 'open') {
            OpenPath(item.dir).catch((e) => appendLog(`ERROR: ${e}`));
          } else if (action === 'delete') {
            try {
              await DeleteHistoryEntry(item.id);
              appendLog(`Removed history entry ${item.id}`);
              await renderHistory();
            } catch (e) {
              appendLog(`ERROR: ${e}`);
            }
          }
        });
      });
    } catch (e) {
      list.innerHTML = `<div class="file-empty">${e}</div>`;
    }
  };

  $('btn-history').addEventListener('click', async () => {
    $('history-modal').classList.remove('hidden');
    await renderHistory();
  });
  $('btn-history-close').addEventListener('click', () => $('history-modal').classList.add('hidden'));
  $('btn-history-refresh').addEventListener('click', renderHistory);
  $('btn-history-open-root').addEventListener('click', () => OpenHistoryRoot().catch((e) => appendLog(`ERROR: ${e}`)));
  $('history-modal').addEventListener('click', (e) => {
    if (e.target === $('history-modal')) $('history-modal').classList.add('hidden');
  });

  $('btn-help').addEventListener('click', () => $('help-modal').classList.remove('hidden'));
  $('btn-help-close').addEventListener('click', () => $('help-modal').classList.add('hidden'));
  $('help-modal').addEventListener('click', (e) => {
    if (e.target === $('help-modal')) $('help-modal').classList.add('hidden');
  });

  window.addEventListener('keydown', (e) => {
    if (e.key === 'F1') {
      e.preventDefault();
      $('help-modal').classList.toggle('hidden');
      return;
    }
    if (e.key === 'Escape') {
      $('help-modal').classList.add('hidden');
      $('history-modal').classList.add('hidden');
      $('viewer-modal').classList.add('hidden');
      $('rename-modal').classList.add('hidden');
      $('confirm-modal').classList.add('hidden');
      if (pickingWB) setPickingWB(false);
      return;
    }
    if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'SELECT' || e.target.tagName === 'TEXTAREA')) return;
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c') {
      const sel = window.getSelection();
      if (sel && sel.toString().length > 0) return;
      e.preventDefault();
      copyActiveImage();
      return;
    }
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'v') {
      e.preventDefault();
      GetClipboardFiles()
        .then((files) => {
          if (files && files.length > 0) {
            importPaths(files);
          } else {
            appendLog('No image files on clipboard.');
          }
        })
        .catch((err) => appendLog(`ERROR: ${err}`));
      return;
    }
    if (activeTab === 'input' && e.key === 'ArrowLeft') { stepInput(-1); return; }
    if (activeTab === 'input' && e.key === 'ArrowRight') { stepInput(1); return; }
    if (e.key === '+' || e.key === '=') zoomBy(1.25);
    else if (e.key === '-' || e.key === '_') zoomBy(1 / 1.25);
    else if (e.key === '0') fitImage();
  });
}

init();
