// SPDX-License-Identifier: AGPL-3.0-only

// Copyright (C) 2026 MTN Media Group.

package verum

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"sort"
	"testing"

	"github.com/MTN-Media-Group/mtn-verum/internal/ecc"
	"github.com/MTN-Media-Group/mtn-verum/internal/tiles"
)

func TestCalibrationCorpusThresholds(t *testing.T) {
	if testing.Short() {
		t.Skip("skipped in short mode; corpus calibration takes ~30s")
	}
	cfg := testConfig()
	paths := fixturePaths(t)
	var falseConf, trueConf []float64
	var falseSignal, trueSignal []float64
	var trueBitConfidence []float64
	var unmarkedTileMagnitude, markedTileMagnitude []float64
	var erasureRatios, eccRatios []float64
	var robustSyncPeakRatio []float64
	var flatSyncActive, flatSyncPixels int
	scaleSweep := []float64{0.3, 0.5, 0.75, 1.0, 1.25, 1.5}
	nearestScaleSweep := newScaleSweepStats()
	bilinearScaleSweep := newScaleSweepStats()
	buckets := make([]float64, bitConfidenceBucketCount)
	var bucketSamples float64
	var embedFailures int
	var embedAttempts int
	var scaleEmbedFailures int
	var scaleEmbedAttempts int
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read fixture %s: %v", path, err)
		}
		det, err := Detect(context.Background(), data, "image/png", cfg)
		if err != nil {
			t.Fatalf("detect fixture %s: %v", path, err)
		}
		falseConf = append(falseConf, det.Confidence)
		plane := luminancePlaneFromPNG(t, data)
		active, pixels := syncFlatActivationStats(plane)
		flatSyncActive += active
		flatSyncPixels += pixels
		unmarkedStats := calibrationRecoveryStats(t, data, cfg.ActiveKey, StrengthBalanced)
		falseSignal = append(falseSignal, unmarkedStats.signal)
		unmarkedTileMagnitude = append(unmarkedTileMagnitude, unmarkedStats.tileMagnitude...)
		for _, profile := range []StrengthProfile{StrengthInvisible, StrengthBalanced, StrengthRobust} {
			embedAttempts++
			embedCfg := cfg
			embedCfg.Strength = profile
			res, err := Embed(context.Background(), data, "image/png", testPayload(), embedCfg)
			if err != nil {
				embedFailures++
				t.Logf("calibration embed failed fixture=%s profile=%s err=%v", path, profile, err)
				if profile == StrengthRobust {
					scaleEmbedAttempts++
					scaleEmbedFailures++
					recordScaleSweepFailure(scaleSweep, &nearestScaleSweep, &bilinearScaleSweep)
				}
				continue
			}
			det, err := Detect(context.Background(), res.Data, "image/png", embedCfg)
			if err != nil {
				t.Fatalf("detect marked fixture %s profile %s: %v", path, profile, err)
			}
			if !det.Detected {
				t.Fatalf("marked fixture %s profile %s missed: %s", path, profile, diagnoseDetection(det))
			}
			trueConf = append(trueConf, det.Confidence)
			markedPlane := luminancePlaneFromPNG(t, res.Data)
			if profile == StrengthRobust {
				peak, noise := syncDiffPeak2D(plane.Pixels, markedPlane.Pixels, plane.W, plane.H)
				robustSyncPeakRatio = append(robustSyncPeakRatio, peak/max(noise, 1e-9))
				scaleEmbedAttempts++
				if !recordScaleSweep(t, path, data, embedCfg, scaleSweep, &nearestScaleSweep, &bilinearScaleSweep) {
					scaleEmbedFailures++
				}
			}
			markedStats := calibrationRecoveryStats(t, res.Data, embedCfg.ActiveKey, profile)
			trueSignal = append(trueSignal, markedStats.signal)
			trueBitConfidence = append(trueBitConfidence, markedStats.bitConfidence...)
			markedTileMagnitude = append(markedTileMagnitude, markedStats.selectedTileMagnitude...)
			erasureRatios = append(erasureRatios, markedStats.lowestByteToBitMedianRatio)
			eccRatios = append(eccRatios, markedStats.byteToByteMedianRatios...)
			for i := 0; i < bitConfidenceBucketCount; i++ {
				buckets[i] += det.Details[fmt.Sprintf("bit_confidence_bucket_%d", i)]
			}
			bucketSamples++
		}
	}
	sort.Float64s(falseConf)
	sort.Float64s(trueConf)
	sort.Float64s(falseSignal)
	sort.Float64s(trueSignal)
	sort.Float64s(trueBitConfidence)
	sort.Float64s(unmarkedTileMagnitude)
	sort.Float64s(markedTileMagnitude)
	sort.Float64s(erasureRatios)
	sort.Float64s(eccRatios)
	sort.Float64s(robustSyncPeakRatio)
	fp95 := percentile(falseConf, 0.95)
	tp25 := percentile(trueConf, 0.25)
	tp50 := percentile(trueConf, 0.50)
	tp05 := percentile(trueConf, 0.05)
	falseSignal05 := percentile(falseSignal, 0.05)
	falseSignal95 := percentile(falseSignal, 0.95)
	trueSignal05 := percentile(trueSignal, 0.05)
	trueSignal50 := percentile(trueSignal, 0.50)
	trueBit50 := percentile(trueBitConfidence, 0.50)
	trueBit95 := percentile(trueBitConfidence, 0.95)
	unmarkedTile95 := percentile(unmarkedTileMagnitude, 0.95)
	markedTile05 := percentile(markedTileMagnitude, 0.05)
	erasureTarget := percentile(erasureRatios, 0.05)
	eccRatio25 := percentile(eccRatios, 0.25)
	eccRatio75 := percentile(eccRatios, 0.75)
	robustSyncPeak05 := percentile(robustSyncPeakRatio, 0.05)
	for i := range buckets {
		buckets[i] /= max(1, bucketSamples)
	}
	lowNoiseFloorTarget := falseSignal05
	highSignalFloorTarget := trueSignal50
	possibleTarget := (fp95 + tp50) / 2
	flatActivationRatio := float64(flatSyncActive) / float64(max(1, flatSyncPixels))
	nearestScaleLow, nearestScaleHigh, nearestScaleOK := successfulScaleRange(scaleSweep, nearestScaleSweep)
	_, bilinearScaleHigh, bilinearScaleOK := successfulScaleRange(scaleSweep, bilinearScaleSweep)
	t.Logf("calibration fixtures=%d profiles=3 embed_failures=%d false_conf_p95=%.3f true_conf_p05=%.3f true_conf_p25=%.3f true_conf_p50=%.3f false_signal_p05=%.4f false_signal_p95=%.4f true_signal_p05=%.4f true_signal_p50=%.4f true_bit_p50=%.4f true_bit_p95=%.4f unmarked_tile_p95=%.4f marked_tile_p05=%.4f erasure_ratio_p05=%.4f ecc_ratio_p25=%.4f ecc_ratio_p75=%.4f flat_sync_activation=%.4f robust_sync_diff_peak_p05=%.3f nearest_scale_successes=%v bilinear_scale_successes=%v buckets=%v", len(paths), embedFailures, fp95, tp05, tp25, tp50, falseSignal05, falseSignal95, trueSignal05, trueSignal50, trueBit50, trueBit95, unmarkedTile95, markedTile05, erasureTarget, eccRatio25, eccRatio75, flatActivationRatio, robustSyncPeak05, nearestScaleSweep.successes, bilinearScaleSweep.successes, buckets)
	if ratio, ok := embedFailureRatio(embedFailures, embedAttempts); !ok || ratio > maxCalibrationEmbedFailureRatio {
		t.Fatalf("calibration embed failure ratio %.2f%% exceeds %.2f%%: failures=%d attempts=%d", ratio*100, maxCalibrationEmbedFailureRatio*100, embedFailures, embedAttempts)
	}
	if ratio, ok := embedFailureRatio(scaleEmbedFailures, scaleEmbedAttempts); !ok || ratio > maxCalibrationScaleSweepEmbedFailureRatio {
		t.Fatalf("scale sweep embed failure ratio %.2f%% exceeds %.2f%%: failures=%d attempts=%d", ratio*100, maxCalibrationScaleSweepEmbedFailureRatio*100, scaleEmbedFailures, scaleEmbedAttempts)
	}
	if fp95 >= detectionPossibleThreshold {
		t.Fatalf("false-positive confidence p95 %.3f must stay below possible threshold", fp95)
	}
	if tp05 < detectionDetectedThreshold {
		t.Fatalf("true-positive confidence p05 %.3f must meet detection threshold", tp05)
	}
	assertWithin30Percent(t, "lowNoiseFloor", lowNoiseFloor, lowNoiseFloorTarget)
	assertWithin30Percent(t, "highSignalFloor", highSignalFloor, highSignalFloorTarget)
	assertWithin30Percent(t, "tileMagnitudeGate", tileMagnitudeGate, unmarkedTile95)
	assertWithin30Percent(t, "erasureMedianFactor", erasureMedianFactor, erasureTarget)
	assertWithin30Percent(t, "detectionPossibleThreshold", detectionPossibleThreshold, possibleTarget)
	assertWithin30Percent(t, "detectionDetectedThreshold", detectionDetectedThreshold, tp25)
	if ecc.ConfidenceErasureFactor < eccRatio25*0.70 || ecc.ConfidenceErasureFactor > eccRatio75*1.30 {
		t.Fatalf("ECC confidence factor %.3f drifted more than 30%% outside marked byte/median ratio p25 %.3f and p75 %.3f", ecc.ConfidenceErasureFactor, eccRatio25, eccRatio75)
	}
	if flatActivationRatio >= 0.05 {
		t.Fatalf("sync texture mask activated on %.2f%% of corpus flat-region pixels, want < 5%%", flatActivationRatio*100)
	}
	if robustSyncPeak05 < 5 {
		t.Fatalf("robust sync FFT diff peak p05 %.3f must be at least 5x the unmarked diff baseline", robustSyncPeak05)
	}
	if !nearestScaleOK {
		t.Fatalf("nearest scale sweep had no successful corpus recovery points: successes=%v trials=%v", nearestScaleSweep.successes, nearestScaleSweep.trials)
	}
	if !bilinearScaleOK {
		t.Fatalf("bilinear scale sweep had no successful corpus recovery points: successes=%v trials=%v", bilinearScaleSweep.successes, bilinearScaleSweep.trials)
	}
	const claimedHalfScale = 0.5          // reason: README/NOTICE/CHANGELOG claim 0.5x robust downscale detection.
	const claimedThreeQuarterScale = 0.75 // reason: README/NOTICE/CHANGELOG claim 0.75x bilinear robust downscale detection.
	assertClaimedScaleSuccess(t, claimedHalfScale, "nearest", nearestScaleSweep)
	assertClaimedScaleSuccess(t, claimedThreeQuarterScale, "bilinear", bilinearScaleSweep)
	assertWithin30Percent(t, "syncScaleClampLow nearest", syncScaleClampLow, nearestScaleLow)
	assertWithin30Percent(t, "syncScaleClampHigh nearest", syncScaleClampHigh, nearestScaleHigh)
	assertWithin30Percent(t, "syncScaleClampHigh bilinear", syncScaleClampHigh, bilinearScaleHigh)
}

type calibrationStats struct {
	signal                     float64
	bitConfidence              []float64
	tileMagnitude              []float64
	rawTileMagnitude           []float64
	selectedTileMagnitude      []float64
	lowestByteToBitMedianRatio float64
	byteToByteMedianRatios     []float64
}

func calibrationRecoveryStats(t *testing.T, data []byte, key Key, profile StrengthProfile) calibrationStats {
	t.Helper()
	payload := testPayload()
	digest, err := computeDigest(&payload, key.Secret)
	if err != nil {
		t.Fatalf("compute calibration digest: %v", err)
	}
	expectedBits := ecc.BitsOf(ecc.Frame(byte(PayloadVersion), keyIDBytes(key.ID), digest))
	plane := luminancePlaneFromPNG(t, data)
	tileSize := tileSizeForDimensions(plane.W, plane.H)
	all, err := shiftedTiles(context.Background(), plane, tileSize, 0, 0)
	if err != nil {
		t.Fatalf("shift calibration tiles: %v", err)
	}
	idxs := alphaGatedTiles(all)
	if len(idxs) == 0 {
		return calibrationStats{}
	}
	pairsPerBlock := pairsPerSubBlock(tileSize, frameBits)
	selected := selectDetectTiles(all, idxs, minEmbedTilesFor(profile, len(all)))
	var best calibrationStats
	for _, positions := range detectionPositionSets() {
		allStats := calibrationStatsForIdxs(plane, all, idxs, pairsPerBlock, key, positions, expectedBits)
		selectedStats := calibrationStatsForIdxs(plane, all, selected, pairsPerBlock, key, positions, expectedBits)
		allStats.selectedTileMagnitude = selectedStats.rawTileMagnitude
		if allStats.signal > best.signal {
			best = allStats
		}
	}
	return best
}

func calibrationStatsForIdxs(y *tiles.Plane, all []tiles.Tile, idxs []int, pairsPerBlock int, key Key, positions [][2]int, expectedBits []uint8) calibrationStats {
	acc := make([]float64, frameBits)
	tileMagnitude := make([]float64, 0, len(idxs))
	rawTileMagnitude := make([]float64, 0, len(idxs))
	supporting := 0
	for _, ti := range idxs {
		votes := recoverTileVotes(y.Pixels, y.W, &all[ti], pairsPerBlock, key, positions)
		var mag float64
		var aligned float64
		for j, v := range votes {
			mag += math.Abs(v)
			if expectedBits[j%len(expectedBits)] == 1 {
				aligned += v
			} else {
				aligned -= v
			}
		}
		meanAbsMag := mag / float64(max(1, len(votes)))
		tileMagnitude = append(tileMagnitude, aligned/float64(max(1, len(votes))))
		rawTileMagnitude = append(rawTileMagnitude, meanAbsMag)
		if meanAbsMag < tileMagnitudeGate {
			continue
		}
		supporting++
		for j, v := range votes {
			acc[j%len(acc)] += v
		}
	}
	bitConfidence := make([]float64, frameBits)
	var totalMag float64
	for i, v := range acc {
		totalMag += math.Abs(v)
		if supporting > 0 {
			bitConfidence[i] = math.Abs(v) / float64(supporting)
		}
	}
	var signal float64
	if supporting > 0 {
		signal = totalMag / float64(frameBits*supporting)
	}
	lowestByteToBitMedianRatio, byteToByteMedianRatios := calibrationByteConfidenceRatios(bitConfidence)
	return calibrationStats{
		signal:                     signal,
		bitConfidence:              bitConfidence,
		tileMagnitude:              tileMagnitude,
		rawTileMagnitude:           rawTileMagnitude,
		lowestByteToBitMedianRatio: lowestByteToBitMedianRatio,
		byteToByteMedianRatios:     byteToByteMedianRatios,
	}
}

func calibrationByteConfidenceRatios(bitConfidence []float64) (float64, []float64) {
	bitMedian := medianPositive(bitConfidence)
	byteConfidence := make([]float64, ecc.FrameSize)
	for i := 0; i < ecc.FrameSize; i++ {
		for b := 0; b < 8; b++ {
			byteConfidence[i] += bitConfidence[i*8+b]
		}
		byteConfidence[i] /= 8
	}
	sortedBytes := append([]float64(nil), byteConfidence...)
	sort.Float64s(sortedBytes)
	byteMedian := percentile(sortedBytes, 0.50)
	var lowestByteToBitMedianRatio float64
	if bitMedian > 0 {
		lowestByteToBitMedianRatio = sortedBytes[0] / bitMedian
	}
	byteToByteMedianRatios := make([]float64, 0, len(byteConfidence))
	for _, v := range byteConfidence {
		if byteMedian > 0 {
			byteToByteMedianRatios = append(byteToByteMedianRatios, v/byteMedian)
		}
	}
	return lowestByteToBitMedianRatio, byteToByteMedianRatios
}

func assertWithin30Percent(t *testing.T, name string, got, want float64) {
	t.Helper()
	if want == 0 {
		if got != 0 {
			t.Fatalf("%s %.4f drifted from zero target; relative drift is undefined", name, got)
		}
		return
	}
	if math.Abs(got-want)/want > 0.30+1e-12 {
		t.Fatalf("%s %.4f drifted more than 30%% from target %.4f", name, got, want)
	}
}

const maxCalibrationEmbedFailureRatio = 0.30           // reason: corpus tolerance for embed failures across realistic textures.
const maxCalibrationScaleSweepEmbedFailureRatio = 0.40 // reason: 1024px scale probes re-embed resized fixtures with less usable capacity.
const corpusSuccessRate = 0.80                         // reason: permits at most 20% corpus misses while preserving broad-scale calibration coverage.

func embedFailureRatio(failures, attempts int) (float64, bool) {
	if attempts == 0 {
		return 0, false
	}
	return float64(failures) / float64(attempts), true
}

func syncFlatActivationStats(p *tiles.Plane) (active, total int) {
	const nearFlatMargin = 1.30 // reason: defines the near-flat corpus slice used to enforce the 5% sync-activation ceiling.
	for py := 0; py < p.H; py++ {
		for px := 0; px < p.W; px++ {
			variance, edgeMean := syncLocalTextureStats(p, px, py)
			if variance >= syncTextureVarianceThreshold*nearFlatMargin && edgeMean >= syncTextureEdgeThreshold*nearFlatMargin {
				continue
			}
			total++
			if syncTextureMask(p, px, py) > 0 {
				active++
			}
		}
	}
	return active, total
}

func syncLocalTextureStats(p *tiles.Plane, px, py int) (variance, edgeMean float64) {
	x0, x1 := max(0, px-syncTextureRadius), min(p.W-1, px+syncTextureRadius)
	y0, y1 := max(0, py-syncTextureRadius), min(p.H-1, py+syncTextureRadius)
	var sum, sumSq, edges float64
	var n int
	for y := y0; y <= y1; y++ {
		row := y * p.W
		for x := x0; x <= x1; x++ {
			v := p.Pixels[row+x]
			sum += v
			sumSq += v * v
			n++
			if x < x1 {
				edges += math.Abs(p.Pixels[row+x+1] - v)
			}
			if y < y1 {
				edges += math.Abs(p.Pixels[(y+1)*p.W+x] - v)
			}
		}
	}
	if n == 0 {
		return 0, 0
	}
	mean := sum / float64(n)
	return max(0, sumSq/float64(n)-mean*mean), edges / float64(n)
}

type scaleSweepStats struct {
	trials    map[float64]int
	successes map[float64]int
}

func newScaleSweepStats() scaleSweepStats {
	return scaleSweepStats{
		trials:    make(map[float64]int),
		successes: make(map[float64]int),
	}
}

func recordScaleSweepFailure(scales []float64, nearest, bilinear *scaleSweepStats) {
	for _, scale := range scales {
		nearest.trials[scale]++
		bilinear.trials[scale]++
	}
}

func recordScaleSweep(t *testing.T, fixture string, data []byte, cfg Config, scales []float64, nearest, bilinear *scaleSweepStats) bool {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode scale fixture %s: %v", fixture, err)
	}
	base := encodePNG(resizeImageNearest(img, 1024, 1024))
	res, err := Embed(context.Background(), base, "image/png", testPayload(), cfg)
	if err != nil {
		t.Logf("scale sweep omitted fixture=%s err=%v", fixture, err)
		recordScaleSweepFailure(scales, nearest, bilinear)
		return false
	}
	marked, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode scale marked fixture %s: %v", fixture, err)
	}
	b := marked.Bounds()
	for _, scale := range scales {
		w := max(1, int(math.Round(float64(b.Dx())*scale)))
		h := max(1, int(math.Round(float64(b.Dy())*scale)))
		recordScaledDetection(t, fixture, "nearest", marked, w, h, scale, cfg, nearest, resizeImageNearest)
		recordScaledDetection(t, fixture, "bilinear", marked, w, h, scale, cfg, bilinear, resizeImageBilinear)
	}
	return true
}

func recordScaledDetection(t *testing.T, fixture, resampler string, marked image.Image, w, h int, scale float64, cfg Config, stats *scaleSweepStats, resize func(image.Image, int, int) image.Image) {
	t.Helper()
	stats.trials[scale]++
	det, err := Detect(context.Background(), encodeFastPNG(resize(marked, w, h)), "image/png", cfg)
	if err != nil {
		t.Fatalf("detect %s scaled fixture %s scale %.2f: %v", resampler, fixture, scale, err)
	}
	if det.Detected {
		stats.successes[scale]++
	}
}

func successfulScaleRange(scales []float64, stats scaleSweepStats) (low, high float64, ok bool) {
	for _, scale := range scales {
		if stats.trials[scale] == 0 || float64(stats.successes[scale])/float64(stats.trials[scale]) < corpusSuccessRate {
			continue
		}
		if !ok {
			low = scale
			ok = true
		}
		high = scale
	}
	return low, high, ok
}

func assertClaimedScaleSuccess(t *testing.T, scale float64, resampler string, stats scaleSweepStats) {
	t.Helper()
	trials := stats.trials[scale]
	if trials == 0 {
		t.Fatalf("scale=%.2f resampler=%s had no corpus trials", scale, resampler)
	}
	rate := float64(stats.successes[scale]) / float64(trials)
	if rate < corpusSuccessRate {
		t.Fatalf("scale=%.2f resampler=%s corpus success rate %.3f below %.3f", scale, resampler, rate, corpusSuccessRate)
	}
}
