package main

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CorrectionOptions defines non-destructive post-stack image adjustments
// suited for microscopy focus-stacked outputs.
type CorrectionOptions struct {
	Enabled      bool    `json:"enabled"`
	AutoLevels   bool    `json:"autoLevels"`
	AutoWB       bool    `json:"autoWB"`
	UsePickedWB  bool    `json:"usePickedWB"`
	WBGainR      float64 `json:"wbGainR"`
	WBGainG      float64 `json:"wbGainG"`
	WBGainB      float64 `json:"wbGainB"`
	Exposure     float64 `json:"exposure"`    // -50 .. +50
	Contrast     float64 `json:"contrast"`    // -50 .. +50
	Highlights   float64 `json:"highlights"`  // -100 .. +100 (Photoshop-style Lichter)
	Gamma        float64 `json:"gamma"`       // 0.5 .. 2.5 (default 1.0)
	Saturation   float64 `json:"saturation"`  // -50 .. +50
	Temperature  float64 `json:"temperature"` // -50 (cool) .. +50 (warm)
	Sharpen      float64 `json:"sharpen"`     // 0 .. 100
	AutoOnFinish bool    `json:"autoOnFinish"`
}

// WBPickResult holds the sampled neutral point RGB and computed gains.
type WBPickResult struct {
	R     uint8   `json:"r"`
	G     uint8   `json:"g"`
	B     uint8   `json:"b"`
	GainR float64 `json:"gainR"`
	GainG float64 `json:"gainG"`
	GainB float64 `json:"gainB"`
	Hex   string  `json:"hex"`
}

// imageCache avoids re-decoding large images on every slider drag.
type imageCache struct {
	mu      sync.Mutex
	path    string
	modTime time.Time
	full    image.Image
	preview image.Image
}

var corrCache imageCache

func (c CorrectionOptions) isNeutral() bool {
	return !c.AutoLevels && !c.AutoWB && !c.UsePickedWB &&
		c.Exposure == 0 && c.Contrast == 0 && c.Highlights == 0 &&
		(c.Gamma == 0 || c.Gamma == 1) &&
		c.Saturation == 0 && c.Temperature == 0 && c.Sharpen == 0
}

func clamp255(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func loadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image %s: %w", path, err)
	}
	return img, nil
}

// downscaleNearestOrBilinear creates a fast ~maxEdge preview image.
func downscalePreview(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxEdge && h <= maxEdge {
		return src
	}
	var nw, nh int
	if w >= h {
		nw = maxEdge
		nh = int(float64(h) * float64(maxEdge) / float64(w))
	} else {
		nh = maxEdge
		nw = int(float64(w) * float64(maxEdge) / float64(h))
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := b.Min.Y + y*h/nh
		for x := 0; x < nw; x++ {
			sx := b.Min.X + x*w/nw
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

func getCachedImages(path string, needPreview bool) (image.Image, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	corrCache.mu.Lock()
	defer corrCache.mu.Unlock()

	if corrCache.path != path || !corrCache.modTime.Equal(st.ModTime()) || corrCache.full == nil {
		img, err := loadImage(path)
		if err != nil {
			return nil, err
		}
		corrCache.path = path
		corrCache.modTime = st.ModTime()
		corrCache.full = img
		corrCache.preview = downscalePreview(img, 1400)
	}
	if needPreview {
		return corrCache.preview, nil
	}
	return corrCache.full, nil
}

func saveImage(img image.Image, path string, quality int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".png" {
		return png.Encode(f, img)
	}
	if quality <= 0 || quality > 100 {
		quality = 95
	}
	return jpeg.Encode(f, img, &jpeg.Options{Quality: quality})
}

func applyCorrections(src image.Image, opts CorrectionOptions) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))

	n := w * h
	buf := make([]float64, n*3)
	alphas := make([]uint8, n)

	var sumR, sumG, sumB float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			i := y*w + x
			r, g, bl := float64(c.R), float64(c.G), float64(c.B)
			buf[i*3] = r
			buf[i*3+1] = g
			buf[i*3+2] = bl
			alphas[i] = c.A

			sumR += r
			sumG += g
			sumB += bl
		}
	}

	// 1. White Balance (interactive picked WB takes precedence over Auto WB)
	wbR, wbG, wbB := 1.0, 1.0, 1.0
	if opts.UsePickedWB && opts.WBGainR > 0 && opts.WBGainG > 0 && opts.WBGainB > 0 {
		wbR, wbG, wbB = opts.WBGainR, opts.WBGainG, opts.WBGainB
	} else if opts.AutoWB && n > 0 {
		avgR := sumR / float64(n)
		avgG := sumG / float64(n)
		avgB := sumB / float64(n)
		avg := (avgR + avgG + avgB) / 3.0
		if avgR > 1 {
			wbR = math.Max(0.7, math.Min(1.4, avg/avgR))
		}
		if avgG > 1 {
			wbG = math.Max(0.7, math.Min(1.4, avg/avgG))
		}
		if avgB > 1 {
			wbB = math.Max(0.7, math.Min(1.4, avg/avgB))
		}
	}

	// 2. Auto Levels (0.5% - 99.5% luminance stretch + gentle midtone normalization),
	// computed after White Balance gains are applied.
	lvlLo, lvlScale := 0.0, 1.0
	autoGamma := 1.0
	if opts.AutoLevels && n > 0 {
		var wbHist [256]int
		for i := 0; i < n; i++ {
			r := buf[i*3] * wbR
			g := buf[i*3+1] * wbG
			bl := buf[i*3+2] * wbB
			lum := int(0.2126*r + 0.7152*g + 0.0722*bl + 0.5)
			if lum < 0 {
				lum = 0
			} else if lum > 255 {
				lum = 255
			}
			wbHist[lum]++
		}
		loTarget := int(float64(n) * 0.005)
		hiTarget := int(float64(n) * 0.995)
		cum := 0
		lo, hi := 0, 255
		foundLo := false
		for i := 0; i < 256; i++ {
			cum += wbHist[i]
			if !foundLo && cum >= loTarget {
				lo = i
				foundLo = true
			}
			if cum >= hiTarget {
				hi = i
				break
			}
		}
		if hi-lo > 10 {
			lvlLo = float64(lo)
			lvlScale = 255.0 / float64(hi-lo)
		}

		// Median luminance after the linear stretch, used for gentle midtone gamma normalization.
		medTarget := n / 2
		cum = 0
		medRaw := 128
		for i := 0; i < 256; i++ {
			cum += wbHist[i]
			if cum >= medTarget {
				medRaw = i
				break
			}
		}
		medNorm := ((float64(medRaw) - lvlLo) * lvlScale) / 255.0
		if medNorm > 0.05 && medNorm < 0.95 {
			// Blend median halfway toward neutral midtone (0.50) and clamp gamma safely.
			target := medNorm + (0.50-medNorm)*0.50
			g := math.Log(target) / math.Log(medNorm)
			if g < 0.60 {
				g = 0.60
			} else if g > 1.65 {
				g = 1.65
			}
			autoGamma = g
		}
	}

	// Precompute scalar factors.
	gamma := opts.Gamma
	if gamma <= 0 {
		gamma = 1.0
	}
	invGamma := autoGamma / gamma
	exposureFactor := math.Pow(2.0, opts.Exposure/50.0)
	contrastFactor := 1.0 + opts.Contrast/50.0
	if contrastFactor < 0.1 {
		contrastFactor = 0.1
	}
	satFactor := 1.0 + opts.Saturation/50.0
	if satFactor < 0 {
		satFactor = 0
	}
	tempShift := opts.Temperature * 0.6
	hlAmount := opts.Highlights / 100.0 // -1 .. +1

	for i := 0; i < n; i++ {
		r := buf[i*3] * wbR
		g := buf[i*3+1] * wbG
		bl := buf[i*3+2] * wbB

		if opts.AutoLevels {
			r = (r - lvlLo) * lvlScale
			g = (g - lvlLo) * lvlScale
			bl = (bl - lvlLo) * lvlScale
		}

		// Exposure
		r *= exposureFactor
		g *= exposureFactor
		bl *= exposureFactor

		// Temperature (warm/cool)
		r += tempShift
		bl -= tempShift

		// Photoshop-style Highlights (Lichter) recovery/boost:
		// Luminance mask activates smoothly in upper midtones -> pure white,
		// leaving shadows and dark midtones untouched.
		if hlAmount != 0 {
			lum := (0.2126*r + 0.7152*g + 0.0722*bl) / 255.0
			if lum < 0 {
				lum = 0
			} else if lum > 1 {
				lum = 1
			}
			// Smoothstep-like highlight mask focusing on lum > 0.35
			mask := lum * lum
			if lum > 0.35 {
				t := (lum - 0.35) / 0.65
				mask = t * t * (3.0 - 2.0*t)
			} else {
				mask = 0
			}
			// Negative pulls bright highlights down; positive lifts softly.
			shift := hlAmount * 90.0 * mask
			r += shift
			g += shift
			bl += shift
		}

		// Contrast around midpoint
		r = (r-128.0)*contrastFactor + 128.0
		g = (g-128.0)*contrastFactor + 128.0
		bl = (bl-128.0)*contrastFactor + 128.0

		// Gamma
		if gamma != 1.0 {
			r = 255.0 * math.Pow(math.Max(0, math.Min(1, r/255.0)), invGamma)
			g = 255.0 * math.Pow(math.Max(0, math.Min(1, g/255.0)), invGamma)
			bl = 255.0 * math.Pow(math.Max(0, math.Min(1, bl/255.0)), invGamma)
		}

		// Saturation
		if satFactor != 1.0 {
			lum := 0.2126*r + 0.7152*g + 0.0722*bl
			r = lum + (r-lum)*satFactor
			g = lum + (g-lum)*satFactor
			bl = lum + (bl-lum)*satFactor
		}

		buf[i*3] = r
		buf[i*3+1] = g
		buf[i*3+2] = bl
	}

	// 3. Optional unsharp mask (3x3 box blur difference)
	sharpen := opts.Sharpen / 100.0 * 1.4
	if sharpen > 0 && w > 2 && h > 2 {
		out := make([]float64, len(buf))
		copy(out, buf)
		for y := 1; y < h-1; y++ {
			for x := 1; x < w-1; x++ {
				idx := (y*w + x) * 3
				for c := 0; c < 3; c++ {
					sum := buf[((y-1)*w+(x-1))*3+c] + buf[((y-1)*w+x)*3+c] + buf[((y-1)*w+(x+1))*3+c] +
						buf[(y*w+(x-1))*3+c] + buf[idx+c] + buf[(y*w+(x+1))*3+c] +
						buf[((y+1)*w+(x-1))*3+c] + buf[((y+1)*w+x)*3+c] + buf[((y+1)*w+(x+1))*3+c]
					blur := sum / 9.0
					out[idx+c] = buf[idx+c] + sharpen*(buf[idx+c]-blur)
				}
			}
		}
		buf = out
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			dst.SetNRGBA(x, y, color.NRGBA{
				R: clamp255(buf[i*3]),
				G: clamp255(buf[i*3+1]),
				B: clamp255(buf[i*3+2]),
				A: alphas[i],
			})
		}
	}
	return dst
}

func correctedSiblingPath(srcPath, suffix string) string {
	ext := filepath.Ext(srcPath)
	base := strings.TrimSuffix(srcPath, ext)
	if !strings.EqualFold(ext, ".png") {
		ext = ".jpg"
	}
	return base + suffix + ext
}

// SampleWhiteBalance samples a 5x5 patch at normalized coordinates (normX, normY in 0..1)
// in the original image and returns neutral gray-balancing RGB gains.
func (a *App) SampleWhiteBalance(srcPath string, normX, normY float64) (WBPickResult, error) {
	if strings.TrimSpace(srcPath) == "" {
		return WBPickResult{}, fmt.Errorf("empty image path")
	}
	img, err := getCachedImages(filepath.Clean(srcPath), false)
	if err != nil {
		return WBPickResult{}, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	cx := b.Min.X + int(math.Max(0, math.Min(1, normX))*float64(w-1))
	cy := b.Min.Y + int(math.Max(0, math.Min(1, normY))*float64(h-1))

	var sumR, sumG, sumB float64
	count := 0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			px := cx + dx
			py := cy + dy
			if px < b.Min.X || px >= b.Max.X || py < b.Min.Y || py >= b.Max.Y {
				continue
			}
			c := color.NRGBAModel.Convert(img.At(px, py)).(color.NRGBA)
			sumR += float64(c.R)
			sumG += float64(c.G)
			sumB += float64(c.B)
			count++
		}
	}
	if count == 0 {
		return WBPickResult{}, fmt.Errorf("invalid sample coordinates")
	}
	avgR := sumR / float64(count)
	avgG := sumG / float64(count)
	avgB := sumB / float64(count)
	avg := (avgR + avgG + avgB) / 3.0
	if avg < 20 || (avgR < 20 && avgG < 20 && avgB < 20) {
		return WBPickResult{}, fmt.Errorf("Selected area is too black (RGB %.0f, %.0f, %.0f) — pick a brighter neutral spot.", avgR, avgG, avgB)
	}
	if avg > 245 || avgR >= 252 || avgG >= 252 || avgB >= 252 {
		return WBPickResult{}, fmt.Errorf("Selected area is too white/clipped (RGB %.0f, %.0f, %.0f) — pick a mid-tone neutral spot.", avgR, avgG, avgB)
	}

	gainR := 1.0
	gainG := 1.0
	gainB := 1.0
	if avgR > 1 {
		gainR = math.Max(0.4, math.Min(2.5, avg/avgR))
	}
	if avgG > 1 {
		gainG = math.Max(0.4, math.Min(2.5, avg/avgG))
	}
	if avgB > 1 {
		gainB = math.Max(0.4, math.Min(2.5, avg/avgB))
	}

	r8, g8, b8 := clamp255(avgR), clamp255(avgG), clamp255(avgB)
	return WBPickResult{
		R:     r8,
		G:     g8,
		B:     b8,
		GainR: gainR,
		GainG: gainG,
		GainB: gainB,
		Hex:   fmt.Sprintf("#%02X%02X%02X", r8, g8, b8),
	}, nil
}

// ApplyImageCorrection generates a corrected preview (or saved full-res output) image from srcPath.
func (a *App) ApplyImageCorrection(srcPath string, opts CorrectionOptions, saveFinal bool, jpgQuality int) (string, error) {
	corrCopy := opts
	a.mu.Lock()
	a.lastCorr = &corrCopy
	a.mu.Unlock()

	if strings.TrimSpace(srcPath) == "" {
		return "", fmt.Errorf("empty image path")
	}
	clean := filepath.Clean(srcPath)
	img, err := getCachedImages(clean, !saveFinal)
	if err != nil {
		return "", err
	}
	if opts.isNeutral() && !saveFinal {
		return clean, nil
	}
	corrected := applyCorrections(img, opts)

	var outPath string
	if saveFinal {
		outPath = correctedSiblingPath(clean, "_corrected")
	} else {
		outPath = filepath.Join(os.TempDir(), "focus-stack-gui-preview.jpg")
	}

	quality := jpgQuality
	if !saveFinal {
		quality = 88
	}
	if err := saveImage(corrected, outPath, quality); err != nil {
		return "", err
	}
	return outPath, nil
}
