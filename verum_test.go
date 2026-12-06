// SPDX-License-Identifier: AGPL-3.0-only

// Copyright (C) 2026 MTN Media Group.

package verum

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"math/cmplx"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/MTN-Media-Group/mtn-verum/internal/dct"
	"github.com/MTN-Media-Group/mtn-verum/internal/ecc"
	"github.com/MTN-Media-Group/mtn-verum/internal/quality"
	"github.com/MTN-Media-Group/mtn-verum/internal/tiles"
	xdraw "golang.org/x/image/draw"
	"gonum.org/v1/gonum/dsp/fourier"
)

func textureImage(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r := 110 + 60*math.Sin(float64(x)*0.18) + 20*math.Cos(float64(y)*0.07)
			g := 130 + 50*math.Cos(float64(x+y)*0.11) + 15*math.Sin(float64(x-y)*0.05)
			b := 100 + 40*math.Sin(float64(x)*0.22+float64(y)*0.13) + 25*math.Cos(float64(y)*0.03)
			img.Pix[y*img.Stride+x*4+0] = clip255(r)
			img.Pix[y*img.Stride+x*4+1] = clip255(g)
			img.Pix[y*img.Stride+x*4+2] = clip255(b)
			img.Pix[y*img.Stride+x*4+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func flatImage(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	drawColor := color.RGBA{128, 128, 128, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, drawColor)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func textureWithFlatPatchImage(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < 128 && y < 128 {
				img.Pix[y*img.Stride+x*4+0] = 128
				img.Pix[y*img.Stride+x*4+1] = 128
				img.Pix[y*img.Stride+x*4+2] = 128
				img.Pix[y*img.Stride+x*4+3] = 255
				continue
			}
			r := 110 + 60*math.Sin(float64(x)*0.18) + 20*math.Cos(float64(y)*0.07)
			g := 130 + 50*math.Cos(float64(x+y)*0.11) + 15*math.Sin(float64(x-y)*0.05)
			b := 100 + 40*math.Sin(float64(x)*0.22+float64(y)*0.13) + 25*math.Cos(float64(y)*0.03)
			img.Pix[y*img.Stride+x*4+0] = clip255(r)
			img.Pix[y*img.Stride+x*4+1] = clip255(g)
			img.Pix[y*img.Stride+x*4+2] = clip255(b)
			img.Pix[y*img.Stride+x*4+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func transparentTextureImage(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 && y < h/2 {
				continue
			}
			r := 110 + 60*math.Sin(float64(x)*0.18) + 20*math.Cos(float64(y)*0.07)
			g := 130 + 50*math.Cos(float64(x+y)*0.11) + 15*math.Sin(float64(x-y)*0.05)
			b := 100 + 40*math.Sin(float64(x)*0.22+float64(y)*0.13) + 25*math.Cos(float64(y)*0.03)
			img.Pix[y*img.Stride+x*4+0] = clip255(r)
			img.Pix[y*img.Stride+x*4+1] = clip255(g)
			img.Pix[y*img.Stride+x*4+2] = clip255(b)
			img.Pix[y*img.Stride+x*4+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func semitransparentTextureImage(w, h int, straight color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/4 && y < h/4 {
				img.SetNRGBA(x, y, straight)
				continue
			}
			r := 110 + 60*math.Sin(float64(x)*0.18) + 20*math.Cos(float64(y)*0.07)
			g := 130 + 50*math.Cos(float64(x+y)*0.11) + 15*math.Sin(float64(x-y)*0.05)
			b := 100 + 40*math.Sin(float64(x)*0.22+float64(y)*0.13) + 25*math.Cos(float64(y)*0.03)
			img.SetNRGBA(x, y, color.NRGBA{R: clip255(r), G: clip255(g), B: clip255(b), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func testConfig() Config {
	return Config{
		ActiveKey: Key{ID: "k1", Secret: []byte("the quick brown fox jumps over the lazy dog")},
		DetectionKeys: []Key{
			{ID: "k1", Secret: []byte("the quick brown fox jumps over the lazy dog")},
		},
		Strength: StrengthBalanced,
	}
}

func rotationConfig(active Key, detection ...Key) Config {
	return Config{
		ActiveKey:     active,
		DetectionKeys: detection,
		Strength:      StrengthRobust,
	}
}

func testPayload() Payload {
	return Payload{
		GeneratedAt:  time.Unix(1700000000, 0).UTC(),
		Provider:     "mtnai",
		Model:        "flux.1-pro",
		GenerationID: "gen_123",
		AttachmentID: "att_xyz",
		Nonce:        []byte{1, 2, 3, 4},
	}
}

func TestEmbedDetectRoundTrip(t *testing.T) {
	cfg := testConfig()
	src := textureImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	if !res.SelfDetection.Detected {
		t.Fatalf("self-detect did not fire: confidence=%v", res.SelfDetection.Confidence)
	}

	det, err := Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !det.Detected {
		t.Fatalf("detect failed: confidence=%v keyID=%q", det.Confidence, det.KeyID)
	}
	if det.PayloadDigest != res.PayloadDigest {
		t.Fatalf("digest mismatch: got %s want %s", det.PayloadDigest, res.PayloadDigest)
	}
}

func TestDetectSkipsScaleSweepOnNativeDetection(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const nativeDetectionDim = 1024  // reason: large enough to make the skipped 0.5x scale sweep materially expensive.
	const nativeDetectionScale = 1.0 // reason: confirmed native detections must return before resampled scale candidates can win.
	src := textureImage(nativeDetectionDim, nativeDetectionDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	det, err := Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !det.Detected {
		t.Fatalf("native detect failed: %s", diagnoseDetection(det))
	}
	if det.BestScale != nativeDetectionScale {
		t.Fatalf("native detect scale got %.3f want %.3f", det.BestScale, nativeDetectionScale)
	}
}

func TestDetectMissReportsTilesChecked(t *testing.T) {
	cfg := testConfig()
	src := textureImage(512, 512)
	det, err := Detect(context.Background(), src, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if det.Detected || det.Possible {
		t.Fatalf("unexpected detection on unmarked image: detected=%v possible=%v", det.Detected, det.Possible)
	}
	if det.TilesChecked == 0 {
		t.Fatalf("miss did not report checked tiles: %+v", det)
	}
}

func TestDetectRespectsCtxCancellation(t *testing.T) {
	cfg := testConfig()
	const largeCancelDim = 2048 // reason: exercises the large-image sync/resample path if cancellation is missed.
	src := textureImage(largeCancelDim, largeCancelDim)
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		t.Fatalf("decode large fixture: %v", err)
	}
	rgba, err := toRGBA(context.Background(), img)
	if err != nil {
		t.Fatalf("convert large fixture: %v", err)
	}
	plane, _, _, err := splitYCbCr(context.Background(), rgba)
	if err != nil {
		t.Fatalf("split large fixture: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	const cancelBound = 100 * time.Millisecond // reason: canceled detection must return before expensive image phases.
	start := time.Now()
	_, err = Detect(ctx, src, "image/png", cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from Detect, got %v", err)
	}
	if elapsed := time.Since(start); elapsed >= cancelBound {
		t.Fatalf("Detect returned after %v, want under %v", elapsed, cancelBound)
	}

	start = time.Now()
	_, err = detectFromY(ctx, plane, tileSizeForDimensions(largeCancelDim, largeCancelDim), cfg.detectionKeys(), cfg.Detection)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from detectFromY, got %v", err)
	}
	if elapsed := time.Since(start); elapsed >= cancelBound {
		t.Fatalf("detectFromY returned after %v, want under %v", elapsed, cancelBound)
	}
}

func TestEmbedRespectsCtxCancellation(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const largeCancelDim = 2048 // reason: preserves a large fixture while avoiding timing-dependent mid-pipeline cancellation.
	src := textureImage(largeCancelDim, largeCancelDim)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	_, err := Embed(ctx, src, "image/png", testPayload(), cfg)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from Embed, got %v", err)
	}
	const cancelBound = 100 * time.Millisecond // reason: pre-canceled embed should return before full-image work starts.
	if elapsed := time.Since(start); elapsed >= cancelBound {
		t.Fatalf("Embed returned after %v, want under %v", elapsed, cancelBound)
	}
}

func TestConfigValidation(t *testing.T) {
	excessiveScales := make([]float64, maxDetectionScalesEntries+1)
	for i := range excessiveScales {
		excessiveScales[i] = minDetectionScale
	}
	cases := []struct {
		name     string
		forEmbed bool
		mutate   func(*Config)
	}{
		{"empty active key", true, func(cfg *Config) { cfg.ActiveKey = Key{} }},
		{"empty detection key ID", false, func(cfg *Config) {
			cfg.ActiveKey = Key{}
			cfg.DetectionKeys = []Key{{ID: "", Secret: []byte("the quick brown fox jumps over the lazy dog")}}
		}},
		{"short active secret", true, func(cfg *Config) { cfg.ActiveKey.Secret = []byte("short") }},
		{"short detection secret", false, func(cfg *Config) {
			cfg.ActiveKey = Key{}
			cfg.DetectionKeys[0].Secret = []byte("short")
		}},
		{"tiny detection scale", false, func(cfg *Config) { cfg.Detection.Scales = []float64{1e-9} }},
		{"nan detection scale", false, func(cfg *Config) { cfg.Detection.Scales = []float64{math.NaN()} }},
		{"excessive detection scales", false, func(cfg *Config) { cfg.Detection.Scales = excessiveScales }},
		{"nan min ssim", false, func(cfg *Config) { cfg.Quality.MinSSIM = math.NaN() }},
		{"inf max delta", false, func(cfg *Config) { cfg.Quality.MaxDelta = math.Inf(1) }},
		{"min ssim above one", false, func(cfg *Config) { cfg.Quality.MinSSIM = 2 }},
		{"negative max retries", false, func(cfg *Config) { cfg.Quality.MaxRetries = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig()
			tc.mutate(&cfg)
			if err := cfg.validate(tc.forEmbed); !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("expected ErrInvalidConfig, got %v", err)
			}
		})
	}
}

func TestEmbedAndDetectInputValidation(t *testing.T) {
	cfg := testConfig()
	if _, err := Embed(context.Background(), textureImage(128, 128), "image/png", testPayload(), cfg); err != ErrImageTooSmall {
		t.Fatalf("small image: got %v, want ErrImageTooSmall", err)
	}
	if ok, err := IsEmbeddable(flatImage(4097, 1), cfg); ok || !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("oversized image: ok=%v err=%v, want ErrImageTooLarge", ok, err)
	}
	if ok, err := IsEmbeddable(flatImage(512, 512), cfg); ok || !errors.Is(err, ErrNoCapacity) {
		t.Fatalf("flat image: ok=%v err=%v, want ErrNoCapacity", ok, err)
	}
	if _, err := Embed(context.Background(), nil, "image/bmp", testPayload(), cfg); !errors.Is(err, ErrUnsupportedFormat) || !strings.Contains(err.Error(), "image/bmp") {
		t.Fatalf("unsupported output format: got %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, MinImageDim, MinImageDim))
	for y := 0; y < MinImageDim; y++ {
		for x := 0; x < MinImageDim; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 127, G: 127, B: 127, A: 255})
		}
	}
	img.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 20, B: 180, A: 128})
	if _, err := Embed(context.Background(), encodePNG(img), "image/jpeg", testPayload(), cfg); !errors.Is(err, ErrUnsupportedFormat) || !strings.Contains(err.Error(), "JPEG output does not support alpha") {
		t.Fatalf("JPEG alpha input: got %v", err)
	}

	lowQCfg := testConfig()
	lowQCfg.JPEGQuality = 94
	src := textureImage(MinImageDim*2, MinImageDim*2)
	if _, err := Embed(context.Background(), src, "image/jpeg", testPayload(), lowQCfg); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("JPEGQuality 94 on JPEG embed: got %v", err)
	}
	if _, err := Detect(context.Background(), src, "image/png", lowQCfg); err != nil {
		t.Fatalf("detect PNG with JPEGQuality 94: %v", err)
	}
}

func TestKeyIDDoesNotHashCollide(t *testing.T) {
	first := keyIDBytes("uazLcNchboYU")
	second := keyIDBytes("z18jx5rylzRy")
	if bytes.Equal(first[:], second[:]) {
		t.Fatalf("widened key IDs still collide: %x", first)
	}
}

func TestDetectionScalesAreAdditive(t *testing.T) {
	got := detectionScales([]float64{0.6})
	want := []float64{0.5, 0.6, 0.75}
	if len(got) != len(want) {
		t.Fatalf("detectionScales length got %d want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("detectionScales got %v want %v", got, want)
		}
	}
}

func TestVerifyMatchesDigest(t *testing.T) {
	cfg := testConfig()
	src := textureImage(512, 512)
	payload := testPayload()
	res, err := Embed(context.Background(), src, "image/png", payload, cfg)
	if err != nil {
		t.Fatal(err)
	}
	det, err := Verify(context.Background(), res.Data, "image/png", payload, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !det.Detected {
		t.Fatalf("verify failed despite matching payload: confidence=%v", det.Confidence)
	}
	wrongPayload := payload
	wrongPayload.GenerationID = "other-generation"
	mismatch, err := Verify(context.Background(), res.Data, "image/png", wrongPayload, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if mismatch.Detected || mismatch.Possible {
		t.Fatalf("verify accepted wrong payload: detected=%v possible=%v", mismatch.Detected, mismatch.Possible)
	}
}

func TestVerifyRejectsDuplicateDetectionKeyIDs(t *testing.T) {
	cfg := Config{
		DetectionKeys: []Key{
			{ID: "dup", Secret: []byte("first duplicate key secret")},
			{ID: "dup", Secret: []byte("second duplicate key secret")},
		},
	}
	_, err := Verify(context.Background(), []byte("not an image"), "image/png", testPayload(), cfg)
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for duplicate detection key ID, got %v", err)
	}
}

func TestIncludeMetadataControlsEmbedMetadataOnly(t *testing.T) {
	cfg := testConfig()
	src := textureImage(512, 512)
	payload := testPayload()

	res, err := Embed(context.Background(), src, "image/png", payload, cfg)
	if err != nil {
		t.Fatalf("embed without metadata: %v", err)
	}
	if res.Metadata != nil {
		t.Fatalf("default metadata = %#v, want nil", res.Metadata)
	}
	det, err := Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect without metadata: %v", err)
	}
	if len(det.Details) == 0 {
		t.Fatal("DetectResult.Details should always be populated")
	}

	cfg.IncludeMetadata = IncludeMetadataStandard
	res, err = Embed(context.Background(), src, "image/png", payload, cfg)
	if err != nil {
		t.Fatalf("embed with metadata: %v", err)
	}
	if res.Metadata["verum-key-id"] != cfg.ActiveKey.ID {
		t.Fatalf("metadata key ID = %q, want %q", res.Metadata["verum-key-id"], cfg.ActiveKey.ID)
	}
	det, err = Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect with metadata: %v", err)
	}
	if len(det.Details) == 0 {
		t.Fatal("DetectResult.Details should always be populated when metadata is enabled")
	}
}

func TestEmbedQualityReportReflectsJPEGEncoding(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	cfg.JPEGQuality = 95
	src := textureImage(512, 512)
	payload := testPayload()

	noMarkSSIM := jpegTranscodeSSIM(t, src)
	jpegRes, err := Embed(context.Background(), src, "image/jpeg", payload, cfg)
	if err != nil {
		t.Fatalf("embed jpeg: %v", err)
	}
	if jpegRes.Quality.SSIM >= noMarkSSIM {
		t.Fatalf("jpeg quality report SSIM = %.9f, unmarked transcode SSIM = %.9f; want marked JPEG lower", jpegRes.Quality.SSIM, noMarkSSIM)
	}
}

func TestEmbedRejectsPostEncodeQualityViolation(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthBalanced
	const testDim = MinImageDim * 2 // reason: JPEG probe needs multiple usable tiles above the minimum image size.
	src := textureImage(testDim, testDim)
	payload := testPayload()

	noMarkSSIM := jpegTranscodeSSIM(t, src)
	const ssimProbeMargin = 1e-6 // reason: keeps the quality gate just above the best possible JPEG Q95 transcode SSIM.
	cfg.Quality.MinSSIM = noMarkSSIM + ssimProbeMargin
	const postEncodeProbeRetries = 4 // reason: bounds retries while JPEG compression keeps the post-encode SSIM violation permanent.
	cfg.Quality.MaxRetries = postEncodeProbeRetries
	_, err := Embed(context.Background(), src, "image/jpeg", payload, cfg)
	if !errors.Is(err, ErrQualityGateFailed) {
		t.Fatalf("expected ErrQualityGateFailed, got %v", err)
	}
	if !strings.Contains(err.Error(), "post-encode") {
		t.Fatalf("quality gate error should identify post-encode failure: %v", err)
	}
}

func TestPostEncodeQualityGateChecksBeforeSelfDetect(t *testing.T) {
	probeCfg := testConfig()
	probeCfg.Strength = StrengthBalanced
	const testDim = MinImageDim * 2 // reason: JPEG probe needs multiple usable tiles above the minimum image size.
	src := textureImage(testDim, testDim)
	payload := testPayload()

	noMarkSSIM := jpegTranscodeSSIM(t, src)
	cfg := probeCfg
	const ssimProbeMargin = 1e-6 // reason: keeps the quality gate just above the best possible JPEG Q95 transcode SSIM.
	cfg.Quality.MinSSIM = noMarkSSIM + ssimProbeMargin
	const postEncodeProbeRetries = 4 // reason: exercises initial delta plus post-encode attenuation while keeping the test bounded.
	cfg.Quality.MaxRetries = postEncodeProbeRetries
	const impossibleMinTiles = 1 << 20 // reason: fixture cannot supply this many supporting tiles, so self-detect would fail.
	cfg.Detection.MinTiles = impossibleMinTiles
	_, err := Embed(context.Background(), src, "image/jpeg", payload, cfg)
	if !errors.Is(err, ErrQualityGateFailed) {
		t.Fatalf("expected ErrQualityGateFailed, got %v", err)
	}
	if errors.Is(err, ErrSelfDetectionFailed) {
		t.Fatalf("post-encode quality failure was hidden by self-detect failure: %v", err)
	}
	if !strings.Contains(err.Error(), "post-encode") {
		t.Fatalf("quality gate error should identify post-encode failure: %v", err)
	}

	selfCfg := probeCfg
	selfCfg.Strength = StrengthRobust
	selfCfg.Quality.MaxRetries = postEncodeProbeRetries
	selfCfg.Detection.MinTiles = impossibleMinTiles
	_, err = Embed(context.Background(), src, "image/jpeg", payload, selfCfg)
	if !errors.Is(err, ErrSelfDetectionFailed) {
		t.Fatalf("expected terminal ErrSelfDetectionFailed without weaker retries, got %v", err)
	}
}

func TestJPEGQuality95RoundTrip(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	explicit := cfg
	explicit.JPEGQuality = 95
	src := textureImage(512, 512)
	payload := testPayload()
	defaultRes, err := Embed(context.Background(), src, "image/jpeg", payload, cfg)
	if err != nil {
		t.Fatalf("embed default jpeg: %v", err)
	}
	explicitRes, err := Embed(context.Background(), src, "image/jpeg", payload, explicit)
	if err != nil {
		t.Fatalf("embed explicit jpeg: %v", err)
	}
	if !bytes.Equal(defaultRes.Data, explicitRes.Data) {
		t.Fatal("default JPEG output differs from explicit quality 95")
	}
	det, err := Detect(context.Background(), defaultRes.Data, "image/jpeg", cfg)
	if err != nil {
		t.Fatalf("detect default jpeg: %v", err)
	}
	if !det.Detected {
		t.Fatalf("default JPEG quality 95 did not survive: %s", diagnoseDetection(det))
	}
}

func TestCropSurvivalTopLeft12Percent(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := textureImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	cropped := cropImage(img, 61, 61, 512, 512)
	data := encodePNG(cropped)
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect crop: %v", err)
	}
	if !det.Detected {
		t.Fatalf("crop detect failed: %s", diagnoseDetection(det))
	}
}

func TestCropSurvivalAtTilePeriodOffset(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := textureImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	cropped := cropImage(img, DefaultTileSize, DefaultTileSize, 512, 512)
	det, err := Detect(context.Background(), encodePNG(cropped), "image/png", cfg)
	if err != nil {
		t.Fatalf("detect crop: %v", err)
	}
	if !det.Detected {
		t.Fatalf("tile-period crop detect failed: %s", diagnoseDetection(det))
	}
	if det.CropEstimate != DefaultTileSize {
		t.Fatalf("crop estimate got %.1f want %d", det.CropEstimate, DefaultTileSize)
	}
}

func TestCropSurvivalAtMinimumViableSource(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const cropPeriods = 2                                                    // reason: crop capability covers up to two top-left tile periods.
	const retainedTilesPerSide = 5                                           // reason: empirical floor; four retained 64px tiles at 384→256 does not detect.
	const sourceDim = (cropPeriods + retainedTilesPerSide) * DefaultTileSize // reason: smallest tile-aligned source that leaves the retained tile floor.
	const croppedDim = retainedTilesPerSide * DefaultTileSize                // reason: verifies the test exercises the documented retained-tile floor.
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	offset := cropPeriods * DefaultTileSize
	cropped := cropImage(img, offset, offset, sourceDim, sourceDim)
	if cropped.Bounds().Dx() != croppedDim || cropped.Bounds().Dy() != croppedDim {
		t.Fatalf("cropped bounds got %v want %dx%d", cropped.Bounds(), croppedDim, croppedDim)
	}
	det, err := Detect(context.Background(), encodePNG(cropped), "image/png", cfg)
	if err != nil {
		t.Fatalf("detect crop: %v", err)
	}
	if !det.Detected {
		t.Fatalf("minimum-source two-tile-period crop detect failed: %s", diagnoseDetection(det))
	}
	if det.CropEstimate != float64(offset) {
		t.Fatalf("crop estimate got %.1f want %d", det.CropEstimate, offset)
	}
}

func TestCropSurvivalAt2048Source(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := textureImage(2048, 2048)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	const cropPeriods = 2 // reason: regression target crops two 128px tile periods from an adaptive-threshold source.
	offset := cropPeriods * LargeTileSize
	cropped := cropImage(img, offset, offset, 2048, 2048)
	det, err := Detect(context.Background(), encodePNG(cropped), "image/png", cfg)
	if err != nil {
		t.Fatalf("detect crop: %v", err)
	}
	if !det.Detected {
		t.Fatalf("2048-source crop detect failed: %s", diagnoseDetection(det))
	}
}

func TestDownscaleSurvival768LongestSide(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := textureImage(1024, 1024)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageBilinear(img, 768, 768))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect downscale: %v", err)
	}
	if !det.Detected {
		t.Fatalf("downscale detect failed: %s", diagnoseDetection(det))
	}
	if math.Abs(det.BestScale-0.75) > 0.12 {
		t.Fatalf("scale estimate got %.3f want about 0.75", det.BestScale)
	}
}

func TestNearestDownscaleSurvival512LongestSide(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := textureImage(1024, 1024)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageNearest(img, 512, 512))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect downscale: %v", err)
	}
	if !det.Detected {
		t.Fatalf("downscale detect failed: %s", diagnoseDetection(det))
	}
	if math.Abs(det.BestScale-0.5) > 0.12 {
		t.Fatalf("scale estimate got %.3f want about 0.5", det.BestScale)
	}
}

func TestKnownLimitTextureImage1024To512Bilinear(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const sourceDim = 1024                          // reason: reproduces the synthetic texture 0.5x bilinear boundary kept as a known non-claim.
	const halfScaleDivisor = 2                      // reason: exact 0.5x bilinear downscale target.
	const resizedDim = sourceDim / halfScaleDivisor // reason: keeps the test tied to 1024→512 rather than a rounded scale helper.
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageBilinear(img, resizedDim, resizedDim))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect half bilinear: %v", err)
	}
	if det.Detected {
		t.Fatalf("synthetic texture half-bilinear unexpectedly detected; update capability docs and remove known-limit expectation: %s", diagnoseDetection(det))
	}
}

func TestDownscaleHalfAt512SourceDoesNotClaimDetection(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const sourceDim = MinImageDim * 2 // reason: 512px source resized by 0.5x lands exactly at the detection image-size floor.
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageBilinear(img, MinImageDim, MinImageDim))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect half downscale: %v", err)
	}
	if det.Detected {
		t.Fatalf("half downscale claimed detection at unsupported 512 source boundary: %s", diagnoseDetection(det))
	}
}

func TestDownscaleHalfNearestAt512SourceDoesNotClaimDetection(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const sourceDim = MinImageDim * 2 // reason: 512px source resized by 0.5x lands exactly at the detection image-size floor.
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageNearest(img, MinImageDim, MinImageDim))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect half downscale: %v", err)
	}
	if det.Detected {
		t.Fatalf("nearest half downscale claimed detection at unsupported 512 source boundary: %s", diagnoseDetection(det))
	}
}

func TestDownscaleHalfFailsWithSourceBelow512(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const sourceDim = 400 // reason: below the 512 source needed for 0.5x detection coverage; 0.5x leaves the resized image at 200, below MinImageDim.
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	resized := encodePNG(resizeImageBilinear(img, sourceDim/2, sourceDim/2))
	_, err = Detect(context.Background(), resized, "image/png", cfg)
	if !errors.Is(err, ErrImageTooSmall) {
		t.Fatalf("expected ErrImageTooSmall for 200px image, got %v", err)
	}
}

func TestDownscaleThreeQuartersAt342SourceDoesNotClaimDetection(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const sourceDim = 342 // reason: smallest integer source where 0.75x rounds above MinImageDim, but measured decode support still needs more tiles.
	const scale = 0.75    // reason: default downscale sweep includes a three-quarter source-size hypothesis.
	resizedDim := int(math.Round(sourceDim * scale))
	if resizedDim != MinImageDim+1 {
		t.Fatalf("test setup resized dim got %d want %d", resizedDim, MinImageDim+1)
	}
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageBilinear(img, resizedDim, resizedDim))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect three-quarter downscale: %v", err)
	}
	if det.Detected {
		t.Fatalf("three-quarter downscale claimed detection at unsupported 342px source boundary: %s", diagnoseDetection(det))
	}
}

func TestDownscaleThreeQuartersRequires384Source(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	const sourceDim = 384 // reason: measured 0.75x Robust embed/detect floor for 64px tiles is 6x6 source tiles.
	const scale = 0.75    // reason: default downscale sweep includes a three-quarter source-size hypothesis.
	resizedDim := int(math.Round(sourceDim * scale))
	src := textureImage(sourceDim, sourceDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageBilinear(img, resizedDim, resizedDim))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect three-quarter downscale: %v", err)
	}
	if !det.Detected {
		t.Fatalf("three-quarter downscale detect failed: %s", diagnoseDetection(det))
	}
}

func TestLargeImageDownscale(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := textureImage(2048, 2048)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed large image: %v", err)
	}
	if tileSizeForDimensions(2048, 2048) != LargeTileSize {
		t.Fatal("large image did not select large tile size")
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	data := encodePNG(resizeImageBilinear(img, 1024, 1024))
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect large downscale: %v", err)
	}
	if !det.Detected {
		t.Fatalf("large downscale detect failed: %s", diagnoseDetection(det))
	}
	if math.Abs(det.BestScale-0.5) > 0.12 {
		t.Fatalf("scale estimate got %.3f want about 0.5", det.BestScale)
	}
}

func TestProductionDecodeRecovers12Erasures(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	payload := testPayload()
	digest, err := computeDigest(&payload, cfg.ActiveKey.Secret)
	if err != nil {
		t.Fatalf("compute digest: %v", err)
	}
	wantFrame := ecc.Frame(byte(PayloadVersion), keyIDBytes(cfg.ActiveKey.ID), digest)
	detectedFrame := append([]byte(nil), wantFrame...)
	lowConfidenceBytes := make(map[int]bool)
	for i := 0; i < 12; i++ {
		lowConfidenceBytes[i] = true
		detectedFrame[i] ^= 0xff
	}
	// Pin this to the RS boundary: 12 erasures plus two byte errors must recover.
	for _, i := range []int{12, 13} {
		detectedFrame[i] ^= 0xff
	}

	data := forgedDetectionPNG(detectedFrame, lowConfidenceBytes, cfg.ActiveKey)
	det, err := Detect(context.Background(), data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect forged frame: %v", err)
	}
	if !det.Detected {
		t.Fatalf("forged frame detect failed: %s", diagnoseDetection(det))
	}
	if det.PayloadDigest != fmt.Sprintf("%x", digest) {
		t.Fatalf("payload digest got %s want %x", det.PayloadDigest, digest)
	}
}

func TestFalsePositiveSweep(t *testing.T) {
	cfg := testConfig()
	for _, kind := range []string{"gradient", "dark", "screenshot", "portrait", "noisy"} {
		for i := 0; i < 10; i++ {
			path := filepath.Join("testdata", fmt.Sprintf("%s_%02d.png", kind, i))
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read fixture %s: %v", path, err)
			}
			det, err := Detect(context.Background(), data, "image/png", cfg)
			if err != nil {
				t.Fatalf("detect fixture %s: %v", path, err)
			}
			if det.Confidence >= 0.50 {
				t.Fatalf("false positive risk on %s: confidence=%v", path, det.Confidence)
			}
		}
	}
}

func TestDetectNoAlphaTilesPopulatesDetails(t *testing.T) {
	cfg := testConfig()
	img := image.NewNRGBA(image.Rect(0, 0, MinImageDim, MinImageDim))
	det, err := Detect(context.Background(), encodePNG(img), "image/png", cfg)
	if err != nil {
		t.Fatalf("detect transparent image: %v", err)
	}
	if det.Details == nil {
		t.Fatal("DetectResult.Details is nil")
	}
	for _, key := range []string{"sync_peak_strength", "scale_estimate", "crop_x_pixels", "crop_y_pixels", "tiles_checked"} {
		if _, ok := det.Details[key]; !ok {
			t.Fatalf("DetectResult.Details missing %q: %#v", key, det.Details)
		}
	}
	if det.Details["tiles_checked"] != 0 || det.TilesChecked != 0 {
		t.Fatalf("transparent image checked tiles: field=%d details=%.0f", det.TilesChecked, det.Details["tiles_checked"])
	}
}

func TestTransparentPNGPixelsUnmodified(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	src := transparentTextureImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	det, err := Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !det.Detected {
		t.Fatalf("detect failed: confidence=%v", det.Confidence)
	}
	before, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	after, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			if before.At(x, y) != after.At(x, y) {
				t.Fatalf("transparent pixel modified at %d,%d: before=%v after=%v", x, y, before.At(x, y), after.At(x, y))
			}
		}
	}
}

func TestTransparentNRGBARGBPreserved(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	want := color.NRGBA{R: 200, G: 20, B: 180, A: 0}
	img := image.NewNRGBA(image.Rect(0, 0, 512, 512))
	for y := 0; y < 512; y++ {
		for x := 0; x < 512; x++ {
			if x < 64 && y < 64 {
				img.SetNRGBA(x, y, want)
				continue
			}
			r := 110 + 60*math.Sin(float64(x)*0.18) + 20*math.Cos(float64(y)*0.07)
			g := 130 + 50*math.Cos(float64(x+y)*0.11) + 15*math.Sin(float64(x-y)*0.05)
			b := 100 + 40*math.Sin(float64(x)*0.22+float64(y)*0.13) + 25*math.Cos(float64(y)*0.03)
			img.SetNRGBA(x, y, color.NRGBA{R: clip255(r), G: clip255(g), B: clip255(b), A: 255})
		}
	}
	res, err := Embed(context.Background(), encodePNG(img), "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 64; y += 11 {
		for x := 0; x < 64; x += 13 {
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("transparent NRGBA pixel changed at %d,%d: got=%v want=%v", x, y, got, want)
			}
		}
	}
}

func TestLowAlphaRGBPreserved(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	want := color.NRGBA{R: 200, G: 20, B: 180, A: 1} // reason: regression pixel is below the alpha visibility threshold but carries hidden RGB.
	const lowAlphaDim = MinImageDim * 2              // reason: robust embedding needs enough opaque texture around the low-alpha sample.
	const lowAlphaX = 0                              // reason: top-left pixel is easy to resample after PNG round trip.
	const lowAlphaY = 0                              // reason: top-left pixel is easy to resample after PNG round trip.
	img := image.NewNRGBA(image.Rect(0, 0, lowAlphaDim, lowAlphaDim))
	for y := 0; y < lowAlphaDim; y++ {
		for x := 0; x < lowAlphaDim; x++ {
			r := 110 + 60*math.Sin(float64(x)*0.18) + 20*math.Cos(float64(y)*0.07)
			g := 130 + 50*math.Cos(float64(x+y)*0.11) + 15*math.Sin(float64(x-y)*0.05)
			b := 100 + 40*math.Sin(float64(x)*0.22+float64(y)*0.13) + 25*math.Cos(float64(y)*0.03)
			img.SetNRGBA(x, y, color.NRGBA{R: clip255(r), G: clip255(g), B: clip255(b), A: 255})
		}
	}
	img.SetNRGBA(lowAlphaX, lowAlphaY, want)
	res, err := Embed(context.Background(), encodePNG(img), "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	got := color.NRGBAModel.Convert(decoded.At(lowAlphaX, lowAlphaY)).(color.NRGBA)
	if got != want {
		t.Fatalf("low-alpha pixel got=%v want=%v", got, want)
	}
}

func TestPalettedPNGTransparentPixelsPreserved(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	want := color.NRGBA{R: 200, G: 100, B: 50, A: 0} // reason: non-black transparent RGB catches premultiplication loss.
	const palettedPNGDim = MinImageDim * 2           // reason: robust embedding needs enough opaque tiles around the transparent patch.
	const patchDivisor = 4                           // reason: leaves most tiles opaque while still sampling a visible tRNS region.
	const paletteEntries = 256                       // reason: paletted PNG color indexes are byte-sized.
	const transparentIndex = 0                       // reason: index zero carries the tRNS regression color.
	const firstOpaqueIndex = 1                       // reason: opaque texture entries must not overwrite the transparent regression index.
	const opaqueAlpha = 255                          // reason: non-regression palette entries should contribute normal embedding texture.
	const blueStepDivisor = 2                        // reason: creates a different opaque blue sequence without another lookup table.
	const sampleYStep = 11                           // reason: samples multiple transparent rows without checking every pixel.
	const sampleXStep = 13                           // reason: samples columns at a different cadence from rows.

	palette := make(color.Palette, paletteEntries)
	palette[transparentIndex] = want
	for i := firstOpaqueIndex; i < len(palette); i++ {
		palette[i] = color.NRGBA{R: uint8(i), G: uint8(len(palette) - i), B: uint8(i ^ (i / blueStepDivisor)), A: opaqueAlpha}
	}
	img := image.NewPaletted(image.Rect(0, 0, palettedPNGDim, palettedPNGDim), palette)
	patchDim := palettedPNGDim / patchDivisor
	for y := 0; y < palettedPNGDim; y++ {
		for x := 0; x < palettedPNGDim; x++ {
			if x < patchDim && y < patchDim {
				img.SetColorIndex(x, y, transparentIndex)
				continue
			}
			idx := firstOpaqueIndex + (x+y+x*y/palettedPNGDim)%(len(palette)-firstOpaqueIndex)
			img.SetColorIndex(x, y, uint8(idx))
		}
	}
	src := encodePNG(img)
	decodedSrc, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := decodedSrc.(*image.Paletted); !ok {
		t.Fatalf("source decoded as %T, want *image.Paletted", decodedSrc)
	}
	if got := color.NRGBAModel.Convert(decodedSrc.At(0, 0)).(color.NRGBA); got != want {
		t.Fatalf("source transparent palette got=%v want=%v", got, want)
	}
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < patchDim; y += sampleYStep {
		for x := 0; x < patchDim; x += sampleXStep {
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("transparent paletted pixel changed at %d,%d: got=%v want=%v", x, y, got, want)
			}
		}
	}
}

func TestKeyRotationDetectsEmbeddedKey(t *testing.T) {
	keyA := Key{ID: "key-a", Secret: []byte("secret for key a with enough bytes")}
	keyB := Key{ID: "key-b", Secret: []byte("secret for key b with enough bytes")}
	embedCfg := rotationConfig(keyA, keyA)
	src := textureImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), embedCfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	detectCfg := rotationConfig(Key{}, keyA, keyB)
	det, err := Detect(context.Background(), res.Data, "image/png", detectCfg)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !det.Detected || det.KeyID != keyA.ID {
		t.Fatalf("detect key mismatch: detected=%v keyID=%q confidence=%v", det.Detected, det.KeyID, det.Confidence)
	}
}

func TestDetectUsesActiveKeyOverDetectionKeysSameID(t *testing.T) {
	active := Key{ID: "k1", Secret: []byte("active secret for same-id regression")}
	stale := Key{ID: "k1", Secret: []byte("stale secret for same-id regression")}
	cfg := Config{ActiveKey: active, Strength: StrengthBalanced}
	const testDim = MinImageDim * 2 // reason: keeps this regression image cheap while satisfying the minimum image dimension gate.
	src := textureImage(testDim, testDim)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	cfg.DetectionKeys = []Key{stale, active}
	keys := cfg.detectionKeys()
	const activeOnlyKeyCount = 1 // reason: same-ID detection keys are filtered so ActiveKey is the only returned key.
	if len(keys) != activeOnlyKeyCount || keys[0].ID != active.ID || !bytes.Equal(keys[0].Secret, active.Secret) {
		t.Fatalf("detection keys did not prefer active key: %#v", keys)
	}
	det, err := Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	if !det.Detected || det.KeyID != active.ID || det.PayloadDigest != res.PayloadDigest {
		t.Fatalf("detect mismatch: detected=%v keyID=%q digest=%q want %q", det.Detected, det.KeyID, det.PayloadDigest, res.PayloadDigest)
	}
}

func TestVerifyUsesRotatedDetectionKey(t *testing.T) {
	keyA := Key{ID: "key-a", Secret: []byte("secret for key a with enough bytes")}
	keyB := Key{ID: "key-b", Secret: []byte("secret for key b with enough bytes")}
	payload := testPayload()
	src := textureImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", payload, rotationConfig(keyA, keyA))
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	verifyCfg := rotationConfig(keyB, keyA)
	det, err := Verify(context.Background(), res.Data, "image/png", payload, verifyCfg)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !det.Detected || det.KeyID != keyA.ID {
		t.Fatalf("verify key mismatch: detected=%v keyID=%q confidence=%v", det.Detected, det.KeyID, det.Confidence)
	}
}

func TestVoteWeightUniformity(t *testing.T) {
	for _, tileSize := range []int{DefaultTileSize, LargeTileSize} {
		data := textureImage(tileSize*8, tileSize*8)
		plane := luminancePlaneFromPNG(t, data)
		all := tiles.Iterate(plane, tileSize)
		pairsPerBlock := pairsPerSubBlock(tileSize, frameBits)
		bitsPerTile := usableBitsPerTile(tileSize, pairsPerBlock, frameBits)
		idxs := selectTiles(all, frameBits, bitsPerTile, minEmbedTilesFor(StrengthRobust, len(all)))
		if len(idxs) == 0 {
			t.Fatalf("tile size %d selected no tiles", tileSize)
		}
		counts := make([]int, frameBits)
		subBlocks := subBlocksPerTile(tileSize)
		rawBits := pairsPerBlock * subBlocks
		for _, ti := range idxs {
			tile := all[ti]
			for subIdx := 0; subIdx < subBlocks; subIdx++ {
				for j := range derivePairs(testConfig().ActiveKey, tile.Index, subIdx, pairsPerBlock, robustFreqPositions) {
					bitIdx, ok := tileBitIndex(subIdx*pairsPerBlock+j, rawBits, bitsPerTile)
					if !ok {
						continue
					}
					counts[bitIdx%frameBits]++
				}
			}
		}
		want := counts[0]
		if want == 0 {
			t.Fatalf("tile size %d did not write bit 0", tileSize)
		}
		for bit, got := range counts {
			if got != want {
				t.Fatalf("tile size %d bit %d vote count got %d want %d", tileSize, bit, got, want)
			}
		}
	}
}

func TestLargeImageRoundTrip(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthBalanced
	src := textureImage(2048, 2048)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed large image: %v", err)
	}
	if res.Quality.Tiles == 0 || tileSizeForDimensions(2048, 2048) != LargeTileSize {
		t.Fatalf("large tile path not used: tiles=%d", res.Quality.Tiles)
	}
	det, err := Detect(context.Background(), res.Data, "image/png", cfg)
	if err != nil {
		t.Fatalf("detect large image: %v", err)
	}
	if !det.Detected {
		t.Fatalf("large image detect failed: %s", diagnoseDetection(det))
	}
}

func TestSyncInvisibleOnFlatImage(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthBalanced
	src := textureWithFlatPatchImage(512, 512)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	before := luminancePlaneFromPNG(t, src)
	after := luminancePlaneFromPNG(t, res.Data)
	beforeFlat := planeRect(before, image.Rect(16, 16, 112, 112))
	afterFlat := planeRect(after, image.Rect(16, 16, 112, 112))
	ssim := quality.SSIM(beforeFlat.Pixels, afterFlat.Pixels, beforeFlat.W, beforeFlat.H)
	if ssim < 0.998 {
		t.Fatalf("flat-region SSIM got %.6f want >= 0.998", ssim)
	}
	peak, noise := syncDiffPeak2D(beforeFlat.Pixels, afterFlat.Pixels, beforeFlat.W, beforeFlat.H)
	if peak > noise*8 {
		t.Fatalf("sync-frequency diff peak %.6f exceeds noise floor %.6f", peak, noise)
	}
}

func TestPremultipliedAlphaRoundTrip(t *testing.T) {
	cfg := testConfig()
	cfg.Strength = StrengthRobust
	want := color.NRGBA{R: 220, G: 40, B: 150, A: 128}
	src := semitransparentTextureImage(512, 512, want)
	res, err := Embed(context.Background(), src, "image/png", testPayload(), cfg)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 128; y += 17 {
		for x := 0; x < 128; x += 19 {
			got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if absByteDiff(got.R, want.R) > 1 || absByteDiff(got.G, want.G) > 1 || absByteDiff(got.B, want.B) > 1 || absByteDiff(got.A, want.A) > 0 {
				t.Fatalf("semi-transparent color changed at %d,%d: got=%v want=%v", x, y, got, want)
			}
		}
	}
}

func TestSyncBilinearBorderClamp(t *testing.T) {
	src := &tiles.Plane{
		W:      2,
		H:      2,
		Pixels: []float64{10, 20, 200, 220},
		Alpha:  []float64{0.1, 0.2, 0.9, 1.0},
	}
	got, err := resizePlane(context.Background(), src, 4, 4)
	if err != nil {
		t.Fatalf("resize: %v", err)
	}
	wantPixels := map[int]float64{
		0: 10, 1: 12.5, 2: 17.5, 3: 20,
		4: 57.5, 7: 70,
		8: 152.5, 11: 170,
		12: 200, 13: 205, 14: 215, 15: 220,
	}
	wantAlpha := map[int]float64{
		0: 0.1, 1: 0.125, 2: 0.175, 3: 0.2,
		4: 0.3, 7: 0.4,
		8: 0.7, 11: 0.8,
		12: 0.9, 13: 0.925, 14: 0.975, 15: 1.0,
	}
	for idx, want := range wantPixels {
		if math.Abs(got.Pixels[idx]-want) > 1e-9 {
			t.Fatalf("border pixel %d: got %.12f want %.12f", idx, got.Pixels[idx], want)
		}
	}
	for idx, want := range wantAlpha {
		if math.Abs(got.Alpha[idx]-want) > 1e-9 {
			t.Fatalf("border alpha %d: got %.12f want %.12f", idx, got.Alpha[idx], want)
		}
	}
}

func absByteDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func cropImage(src image.Image, x0, y0, x1, y1 int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			dst.Set(x-x0, y-y0, src.At(x, y))
		}
	}
	return dst
}

func resizeImageNearest(src image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	for y := 0; y < h; y++ {
		sy := sb.Min.Y + int(float64(y)*float64(sb.Dy())/float64(h))
		for x := 0; x < w; x++ {
			sx := sb.Min.X + int(float64(x)*float64(sb.Dx())/float64(w))
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

func resizeImageBilinear(src image.Image, w, h int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return dst
}

func forgedDetectionPNG(frame []byte, lowConfidenceBytes map[int]bool, key Key) []byte {
	const size = 512 // reason: forged detection fixture canvas size, big enough to exercise DefaultTileSize tiling.
	bits := ecc.BitsOf(frame)
	plane := &tiles.Plane{
		W:      size,
		H:      size,
		Pixels: make([]float64, size*size),
		Alpha:  make([]float64, size*size),
	}
	for i := range plane.Pixels {
		plane.Pixels[i] = 128
		plane.Alpha[i] = 1
	}
	all := tiles.Iterate(plane, DefaultTileSize)
	pairsPerBlock := pairsPerSubBlock(DefaultTileSize, frameBits)
	for ti := range all {
		writeForgedTile(plane, &all[ti], bits, lowConfidenceBytes, pairsPerBlock, key)
	}
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		row := y * size
		for x := 0; x < size; x++ {
			v := clip255(plane.Pixels[row+x])
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return encodePNG(img)
}

func writeForgedTile(y *tiles.Plane, t *tiles.Tile, bits []uint8, lowConfidenceBytes map[int]bool, pairsPerBlock int, key Key) {
	subN := t.Size / dct.N
	rawBits := pairsPerBlock * subN * subN
	usableBits := usableBitsPerTile(t.Size, pairsPerBlock, len(bits))
	for sr := 0; sr < subN; sr++ {
		for sc := 0; sc < subN; sc++ {
			subIdx := sr*subN + sc
			var block [dct.N * dct.N]float64
			for j, pr := range derivePairs(key, t.Index, subIdx, pairsPerBlock, robustFreqPositions) {
				bitIdx, ok := tileBitIndex(subIdx*pairsPerBlock+j, rawBits, usableBits)
				if !ok {
					continue
				}
				frameBitIdx := bitIdx % len(bits)
				setForgedPair(&block, pr, bits[frameBitIdx], lowConfidenceBytes[frameBitIdx/8])
			}
			dct.Inverse(&block)
			origin := (t.Y+sr*dct.N)*y.W + (t.X + sc*dct.N)
			storeBlock(y.Pixels, y.Alpha, y.W, origin, &block)
		}
	}
}

func setForgedPair(block *[dct.N * dct.N]float64, pair [2][2]int, bit uint8, lowConfidence bool) {
	a := pair[0][0]*dct.N + pair[0][1]
	b := pair[1][0]*dct.N + pair[1][1]
	if lowConfidence {
		if bit == 1 {
			block[a], block[b] = 18, 12
		} else {
			block[a], block[b] = 12, 18
		}
		return
	}
	if bit == 1 {
		block[a], block[b] = 24, 0
	} else {
		block[a], block[b] = 0, 24
	}
}

func encodePNG(img image.Image) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func encodeFastPNG(img image.Image) []byte {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func jpegTranscodeSSIM(t *testing.T, data []byte) float64 {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	const jpegProbeQuality = 95 // reason: matches the public JPEG Q95 output capability under test.
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegProbeQuality}); err != nil {
		t.Fatal(err)
	}
	plane := luminancePlaneFromPNG(t, data)
	report, _, err := qualityReportFromEncoded(context.Background(), buf.Bytes(), plane.Pixels, 0)
	if err != nil {
		t.Fatal(err)
	}
	return report.SSIM
}

func fixturePaths(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "*.png"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	if len(paths) == 0 {
		t.Fatal("no calibration fixtures found")
	}
	return paths
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Round(p * float64(len(sorted)-1)))
	idx = max(0, min(len(sorted)-1, idx))
	return sorted[idx]
}

func luminancePlaneFromPNG(t *testing.T, data []byte) *tiles.Plane {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	rgba, err := toRGBA(context.Background(), img)
	if err != nil {
		t.Fatal(err)
	}
	plane, _, _, err := splitYCbCr(context.Background(), rgba)
	if err != nil {
		t.Fatal(err)
	}
	return plane
}

func planeRect(src *tiles.Plane, r image.Rectangle) *tiles.Plane {
	w, h := r.Dx(), r.Dy()
	out := &tiles.Plane{
		W:      w,
		H:      h,
		Pixels: make([]float64, w*h),
	}
	for y := 0; y < h; y++ {
		copy(out.Pixels[y*w:(y+1)*w], src.Pixels[(r.Min.Y+y)*src.W+r.Min.X:(r.Min.Y+y)*src.W+r.Max.X])
	}
	return out
}

func syncDiffPeak2D(before, after []float64, w, h int) (peak, noise float64) {
	rowFFT := fourier.NewFFT(w)
	cols := w/2 + 1
	spectrum := make([][]complex128, h)
	diff := make([]float64, w)
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			diff[x] = after[row+x] - before[row+x]
		}
		spectrum[y] = rowFFT.Coefficients(nil, diff)
	}
	colFFT := fourier.NewCmplxFFT(h)
	column := make([]complex128, h)
	for x := 0; x < cols; x++ {
		for y := 0; y < h; y++ {
			column[y] = spectrum[y][x]
		}
		coeff := colFFT.Coefficients(nil, column)
		for y := 0; y < h; y++ {
			spectrum[y][x] = coeff[y]
		}
	}
	kx := int(math.Round(float64(w) / syncPeriod))
	ky := int(math.Round(float64(h) / syncPeriod))
	candidates := [][2]int{{kx, 0}, {0, ky}, {0, h - ky}}
	for _, c := range candidates {
		if c[0] < cols && c[1] < h {
			peak = max(peak, cmplx.Abs(spectrum[c[1]][c[0]]))
		}
	}
	var total float64
	var count int
	for y := 0; y < h; y++ {
		for x := 0; x < cols; x++ {
			if x == 0 && y == 0 {
				continue
			}
			if (x == kx && y == 0) || (x == 0 && (y == ky || y == h-ky)) {
				continue
			}
			total += cmplx.Abs(spectrum[y][x])
			count++
		}
	}
	return peak, total / float64(max(1, count))
}

func diagnoseDetection(det *DetectResult) string {
	if det == nil {
		return "sync detection failed before bit recovery"
	}
	if det.Details["sync_peak_strength"] < 1.5 {
		return fmt.Sprintf("sync detection weak: strength=%.3f confidence=%.3f", det.Details["sync_peak_strength"], det.Confidence)
	}
	if det.TilesUsed == 0 {
		return fmt.Sprintf("recovery of bits failed: no supporting tiles, confidence=%.3f", det.Confidence)
	}
	if det.PayloadDigest == "" {
		return fmt.Sprintf("ECC failed: supporting_tiles=%d confidence=%.3f", det.TilesUsed, det.Confidence)
	}
	return fmt.Sprintf("confidence below threshold: confidence=%.3f", det.Confidence)
}
