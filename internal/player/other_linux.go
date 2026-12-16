//go:build linux

package player

// openOther decodes formats the player's built-in decoders do not read
// (AAC/M4A/ALAC, OGG/Opus, APE/WavPack, WMA) on Linux via an on-demand,
// single-threaded FFmpeg process outputting native-rate 32-bit float PCM.
func openOther(dl *download, durationMs int64, format string) (stream, error) {
	switch format {
	case "AAC (M4A)", "AAC", "OGG", "无损压缩（APE/WV）", "WMA":
		return openFFmpegStream(dl, durationMs)
	}
	return nil, &UnsupportedError{Format: format}
}
