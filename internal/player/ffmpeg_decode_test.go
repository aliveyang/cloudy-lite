package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"testing"
)

func buildFloatWAV(rate, ch int, extensible bool, samples []float32) []byte {
	var out bytes.Buffer
	out.WriteString("RIFF")
	binary.Write(&out, binary.LittleEndian, uint32(0xffffffff))
	out.WriteString("WAVE")

	// Include a LIST metadata chunk before fmt to verify chunk skipping.
	out.WriteString("LIST")
	binary.Write(&out, binary.LittleEndian, uint32(5))
	out.Write([]byte("INFOX\x00")) // 5 bytes + 1 pad byte

	out.WriteString("fmt ")
	if extensible {
		binary.Write(&out, binary.LittleEndian, uint32(40))
		binary.Write(&out, binary.LittleEndian, uint16(0xfffe))
		binary.Write(&out, binary.LittleEndian, uint16(ch))
		binary.Write(&out, binary.LittleEndian, uint32(rate))
		binary.Write(&out, binary.LittleEndian, uint32(rate*ch*4))
		binary.Write(&out, binary.LittleEndian, uint16(ch*4))
		binary.Write(&out, binary.LittleEndian, uint16(32))
		binary.Write(&out, binary.LittleEndian, uint16(22))
		binary.Write(&out, binary.LittleEndian, uint16(32))
		binary.Write(&out, binary.LittleEndian, uint32(3))
		// KSDATAFORMAT_SUBTYPE_IEEE_FLOAT starts with 0x0003.
		binary.Write(&out, binary.LittleEndian, uint16(3))
		out.Write(make([]byte, 14))
	} else {
		binary.Write(&out, binary.LittleEndian, uint32(16))
		binary.Write(&out, binary.LittleEndian, uint16(3))
		binary.Write(&out, binary.LittleEndian, uint16(ch))
		binary.Write(&out, binary.LittleEndian, uint32(rate))
		binary.Write(&out, binary.LittleEndian, uint32(rate*ch*4))
		binary.Write(&out, binary.LittleEndian, uint16(ch*4))
		binary.Write(&out, binary.LittleEndian, uint16(32))
	}

	out.WriteString("data")
	binary.Write(&out, binary.LittleEndian, uint32(len(samples)*4))
	for _, s := range samples {
		binary.Write(&out, binary.LittleEndian, math.Float32bits(s))
	}
	return out.Bytes()
}

func TestReadFFmpegWAVHeader(t *testing.T) {
	for _, tc := range []struct {
		name       string
		rate, ch   int
		extensible bool
	}{
		{"44.1k IEEE float", 44100, 2, false},
		{"96k Hi-Res extensible", 96000, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := buildFloatWAV(tc.rate, tc.ch, tc.extensible, []float32{0.25, -0.25})
			r := bytes.NewReader(raw)
			rate, ch, err := readFFmpegWAVHeader(r)
			if err != nil {
				t.Fatalf("readFFmpegWAVHeader: %v", err)
			}
			if rate != tc.rate || ch != tc.ch {
				t.Fatalf("got %d Hz %d ch, want %d Hz %d ch", rate, ch, tc.rate, tc.ch)
			}
			var s [2]uint32
			if err := binary.Read(r, binary.LittleEndian, &s); err != nil {
				t.Fatalf("read payload: %v", err)
			}
			if math.Float32frombits(s[0]) != 0.25 || math.Float32frombits(s[1]) != -0.25 {
				t.Fatalf("payload mismatch: %v %v", math.Float32frombits(s[0]), math.Float32frombits(s[1]))
			}
		})
	}
}

func TestFFmpegArgsLowOverheadAndNativeRate(t *testing.T) {
	fileArgs := ffmpegArgs("/tmp/song.m4a", 12.5)
	if !slices.Contains(fileArgs, "-threads") || !slices.Contains(fileArgs, "1") {
		t.Fatalf("missing single-thread cap: %v", fileArgs)
	}
	if !slices.Contains(fileArgs, "-vn") || !slices.Contains(fileArgs, "pcm_f32le") {
		t.Fatalf("missing audio-only float32 flags: %v", fileArgs)
	}
	if slices.Contains(fileArgs, "-ar") {
		t.Fatalf("must preserve native sample rate without -ar: %v", fileArgs)
	}
	// File input must place -ss before -i for fast input seeking.
	ssIdx := slices.Index(fileArgs, "-ss")
	iIdx := slices.Index(fileArgs, "-i")
	if ssIdx < 0 || iIdx < 0 || ssIdx >= iIdx {
		t.Fatalf("expected -ss before -i for file input: %v", fileArgs)
	}

	pipeArgs := ffmpegArgs("", 5.0)
	ssIdx = slices.Index(pipeArgs, "-ss")
	iIdx = slices.Index(pipeArgs, "-i")
	if ssIdx < 0 || iIdx < 0 || ssIdx <= iIdx {
		t.Fatalf("expected -ss after -i for pipe input: %v", pipeArgs)
	}
}

// TestFFmpegHelperProcess acts as a deterministic mock ffmpeg binary so
// ffmpegStream can be tested cross-platform without requiring ffmpeg installed.
func TestFFmpegHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_FFMPEG_HELPER") != "1" {
		return
	}
	args := os.Args
	idx := slices.Index(args, "--")
	if idx >= 0 {
		args = args[idx+1:]
	}
	seekSec := 0.0
	if ss := slices.Index(args, "-ss"); ss >= 0 && ss+1 < len(args) {
		seekSec, _ = strconv.ParseFloat(args[ss+1], 64)
	}
	if i := slices.Index(args, "-i"); i >= 0 && i+1 < len(args) && args[i+1] == "pipe:0" {
		_, _ = io.Copy(io.Discard, os.Stdin)
	}

	const rate = 96000
	const totalFrames = 16
	startFrame := int(math.Round(seekSec * rate))
	if startFrame > totalFrames {
		startFrame = totalFrames
	}
	samples := make([]float32, 0, (totalFrames-startFrame)*2)
	for f := startFrame; f < totalFrames; f++ {
		samples = append(samples, float32(f)/100.0, -float32(f)/100.0)
	}
	payload := buildFloatWAV(rate, 2, false, samples)
	// Write in awkward 5-byte chunks to exercise partial-frame carry alignment.
	for off := 0; off < len(payload); off += 5 {
		end := min(off+5, len(payload))
		_, _ = os.Stdout.Write(payload[off:end])
	}
	os.Exit(0)
}

func TestFFmpegStreamReadSeekAndClose(t *testing.T) {
	oldFind := findFFmpeg
	oldCmd := startFFmpegCmd
	defer func() {
		findFFmpeg = oldFind
		startFFmpegCmd = oldCmd
	}()

	findFFmpeg = func() string { return os.Args[0] }
	startFFmpegCmd = func(ctx context.Context, bin string, args []string) *exec.Cmd {
		cmdArgs := append([]string{"-test.run=^TestFFmpegHelperProcess$", "--"}, args...)
		cmd := exec.CommandContext(ctx, bin, cmdArgs...)
		cmd.Env = append(os.Environ(), "GO_WANT_FFMPEG_HELPER=1")
		return cmd
	}

	s, err := openFFmpegStream(downloaded([]byte("fake-m4a-bytes")), 1000)
	if err != nil {
		t.Fatalf("openFFmpegStream: %v", err)
	}
	defer s.Close()

	if s.SampleRate() != 96000 || s.Channels() != 2 {
		t.Fatalf("format = %d Hz %d ch, want 96000 Hz 2 ch", s.SampleRate(), s.Channels())
	}

	var got []float32
	buf := make([]float32, 6) // 3 stereo frames per Read
	for {
		n, err := s.Read(buf)
		got = append(got, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
	}
	if len(got) != 32 {
		t.Fatalf("read %d samples, want 32", len(got))
	}
	for f := range 16 {
		wantL := float32(f) / 100.0
		if got[f*2] != wantL || got[f*2+1] != -wantL {
			t.Fatalf("frame %d = (%v, %v), want (%v, %v)", f, got[f*2], got[f*2+1], wantL, -wantL)
		}
	}

	// Seek to frame 10 and verify exact sample continuity.
	if err := s.SetPosition(10); err != nil {
		t.Fatalf("SetPosition: %v", err)
	}
	got = got[:0]
	for {
		n, err := s.Read(buf)
		got = append(got, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Read after seek: %v", err)
		}
	}
	if len(got) != 12 {
		t.Fatalf("read %d samples after seek, want 12", len(got))
	}
	if got[0] != 0.10 || got[1] != -0.10 {
		t.Fatalf("first frame after seek = (%v, %v), want (0.10, -0.10)", got[0], got[1])
	}
}
