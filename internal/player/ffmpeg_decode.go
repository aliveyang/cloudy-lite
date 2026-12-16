package player

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strconv"
	"sync"
)

// On Linux, formats beyond the built-in decoders (AAC/M4A/ALAC, OGG/Opus,
// APE/WavPack, WMA) decode through an on-demand system ffmpeg process:
//   - Zero startup cost when playing MP3/FLAC/WAV/AIFF/DSD.
//   - Single-threaded (-threads 1) with video/subtitle/data streams disabled
//     (-vn -sn -dn) to keep CPU and RAM low on legacy machines.
//   - Outputs native sample rate 32-bit IEEE float stereo WAV (-ac 2
//     -acodec pcm_f32le -f wav), preserving full floating-point headroom and
//     avoiding a separate ffprobe process to discover sample rate.
//   - Immune to FFmpeg C-struct ABI differences across Linux distros.

const (
	ffmpegFeedBufSize = 32 << 10 // 32 KB streaming pipe buffer
	ffmpegReadBufSize = 32 << 10 // 32 KB stdout read buffer
)

var (
	ffmpegLookPath = sync.OnceValue(func() string {
		p, err := exec.LookPath("ffmpeg")
		if err != nil {
			return ""
		}
		return p
	})
	// findFFmpeg is overridden in tests to exercise ffmpegStream without
	// requiring a real ffmpeg binary.
	findFFmpeg = func() string { return ffmpegLookPath() }
	// startFFmpegCmd builds the command for open/seek; overridden in tests.
	startFFmpegCmd = func(ctx context.Context, bin string, args []string) *exec.Cmd {
		return exec.CommandContext(ctx, bin, args...)
	}
)

type ffmpegProc struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stdout io.ReadCloser
	r      *bufio.Reader
	feedWg sync.WaitGroup
}

func (p *ffmpegProc) close() {
	if p == nil {
		return
	}
	p.cancel()
	if p.stdout != nil {
		_ = p.stdout.Close()
	}
	p.feedWg.Wait()
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Wait()
	}
}

type ffmpegStream struct {
	dl     *download
	bin    string
	rate   int
	frames int64
	pos    int64
	spec   *spectrum

	proc   *ffmpegProc
	raw    []byte
	carry  [8]byte
	carryN int
	once   sync.Once
}

func openFFmpegStream(dl *download, durationMs int64) (*ffmpegStream, error) {
	bin := findFFmpeg()
	if bin == "" {
		return nil, errors.New("ffmpeg: not found in PATH")
	}
	proc, rate, err := spawnFFmpeg(bin, dl, 0)
	if err != nil {
		return nil, err
	}
	var frames int64
	if durationMs > 0 {
		frames = durationMs * int64(rate) / 1000
	}
	return &ffmpegStream{
		dl:     dl,
		bin:    bin,
		rate:   rate,
		frames: frames,
		spec:   dl.spectrum(rate, frames),
		proc:   proc,
		raw:    make([]byte, 8192),
	}, nil
}

func ffmpegArgs(inputPath string, seekSec float64) []string {
	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-threads", "1",
	}
	if inputPath != "" {
		if seekSec > 0 {
			args = append(args, "-ss", strconv.FormatFloat(seekSec, 'f', 6, 64))
		}
		args = append(args, "-i", inputPath)
	} else {
		args = append(args, "-i", "pipe:0")
		if seekSec > 0 {
			args = append(args, "-ss", strconv.FormatFloat(seekSec, 'f', 6, 64))
		}
	}
	args = append(args,
		"-vn", "-sn", "-dn",
		"-map_metadata", "-1",
		"-ac", "2",
		"-acodec", "pcm_f32le",
		"-f", "wav",
		"pipe:1",
	)
	return args
}

func spawnFFmpeg(bin string, dl *download, seekSec float64) (*ffmpegProc, int, error) {
	inputPath, isFile := dl.readyFile()
	parentCtx := dl.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	cmd := startFFmpegCmd(ctx, bin, ffmpegArgs(inputPath, seekSec))

	var stdin io.WriteCloser
	var err error
	if !isFile {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			cancel()
			return nil, 0, err
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		cancel()
		return nil, 0, err
	}
	if err := cmd.Start(); err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		_ = stdout.Close()
		cancel()
		return nil, 0, err
	}

	proc := &ffmpegProc{
		cmd:    cmd,
		cancel: cancel,
		stdout: stdout,
		r:      bufio.NewReaderSize(stdout, ffmpegReadBufSize),
	}
	if !isFile {
		proc.feedWg.Add(1)
		go func() {
			defer proc.feedWg.Done()
			defer stdin.Close()
			feedDownload(ctx, dl, stdin)
		}()
	}

	rate, ch, err := readFFmpegWAVHeader(proc.r)
	if err != nil {
		proc.close()
		return nil, 0, err
	}
	if ch != 2 || rate <= 0 {
		proc.close()
		return nil, 0, fmt.Errorf("ffmpeg: unexpected output format %d Hz %d ch", rate, ch)
	}
	return proc, rate, nil
}

// feedDownload streams bytes from dl to w in small fixed chunks without
// loading the whole track into memory, waking promptly if ctx is cancelled.
func feedDownload(ctx context.Context, dl *download, w io.Writer) {
	root := dl.root()
	view := &download{parent: root, ctx: ctx}
	stop := context.AfterFunc(ctx, func() {
		root.mu.Lock()
		root.cond.Broadcast()
		root.mu.Unlock()
	})
	defer stop()

	r := &downloadReader{d: view}
	buf := make([]byte, ffmpegFeedBufSize)
	_, _ = io.CopyBuffer(w, r, buf)
}

// readFFmpegWAVHeader parses the RIFF/WAVE header emitted by ffmpeg -f wav
// -acodec pcm_f32le, stopping right at the start of the "data" payload.
func readFFmpegWAVHeader(r io.Reader) (rate, channels int, err error) {
	var riff [12]byte
	if _, err := io.ReadFull(r, riff[:]); err != nil {
		return 0, 0, fmt.Errorf("ffmpeg: header: %w", err)
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WAVE" {
		return 0, 0, errors.New("ffmpeg: not a WAV stream")
	}
	var gotFmt bool
	var hdr [8]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return 0, 0, fmt.Errorf("ffmpeg: chunk: %w", err)
		}
		id := string(hdr[0:4])
		size := int64(binary.LittleEndian.Uint32(hdr[4:8]))
		switch id {
		case "fmt ":
			if size < 16 || size > 4096 {
				return 0, 0, fmt.Errorf("ffmpeg: bad fmt size %d", size)
			}
			buf := make([]byte, size)
			if _, err := io.ReadFull(r, buf); err != nil {
				return 0, 0, fmt.Errorf("ffmpeg: fmt: %w", err)
			}
			if size%2 == 1 {
				if _, err := io.CopyN(io.Discard, r, 1); err != nil {
					return 0, 0, err
				}
			}
			tag := binary.LittleEndian.Uint16(buf[0:2])
			channels = int(binary.LittleEndian.Uint16(buf[2:4]))
			rate = int(binary.LittleEndian.Uint32(buf[4:8]))
			bits := binary.LittleEndian.Uint16(buf[14:16])
			isFloat := tag == 3 // WAVE_FORMAT_IEEE_FLOAT
			if tag == 0xfffe && len(buf) >= 26 {
				// WAVE_FORMAT_EXTENSIBLE: subformat GUID starts with uint16(3).
				isFloat = binary.LittleEndian.Uint16(buf[24:26]) == 3
			}
			if !isFloat || bits != 32 {
				return 0, 0, fmt.Errorf("ffmpeg: unsupported pcm format tag=%#x bits=%d", tag, bits)
			}
			gotFmt = true
		case "data":
			if !gotFmt {
				return 0, 0, errors.New("ffmpeg: data before fmt")
			}
			return rate, channels, nil
		default:
			skip := size + size%2
			if skip > 0 {
				if _, err := io.CopyN(io.Discard, r, skip); err != nil {
					return 0, 0, fmt.Errorf("ffmpeg: skip %q: %w", id, err)
				}
			}
		}
	}
}

func (s *ffmpegStream) SampleRate() int { return s.rate }
func (s *ffmpegStream) Channels() int   { return 2 }
func (s *ffmpegStream) Len() int64      { return s.frames }

func (s *ffmpegStream) Read(dst []float32) (int, error) {
	if s.proc == nil {
		return 0, io.EOF
	}
	wantSamples := len(dst) / 2 * 2 // stereo frame-aligned
	if wantSamples == 0 {
		return 0, nil
	}
	needBytes := min(wantSamples*4, len(s.raw)/8*8)
	copy(s.raw[:s.carryN], s.carry[:s.carryN])
	minRead := max(0, 8-s.carryN)
	n, err := io.ReadAtLeast(s.proc.r, s.raw[s.carryN:needBytes], minRead)
	total := s.carryN + n
	if total < 8 {
		s.carryN = 0
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return 0, io.EOF
		}
		return 0, err
	}
	// Keep any partial stereo frame (< 8 bytes) for the next Read so float32
	// sample boundaries never drift across arbitrary pipe chunk sizes.
	aligned := total / 8 * 8
	s.carryN = total - aligned
	if s.carryN > 0 {
		copy(s.carry[:s.carryN], s.raw[aligned:total])
	}
	samples := aligned / 4
	for i := range samples {
		bits := binary.LittleEndian.Uint32(s.raw[i*4 : i*4+4])
		dst[i] = math.Float32frombits(bits)
	}
	s.spec.feed(s.pos, dst[:samples])
	s.pos += int64(samples / 2)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return samples, nil
	}
	return samples, err
}

func (s *ffmpegStream) SetPosition(frame int64) error {
	if frame < 0 {
		frame = 0
	}
	old := s.proc
	s.proc = nil
	old.close()

	seekSec := float64(frame) / float64(max(s.rate, 1))
	proc, rate, err := spawnFFmpeg(s.bin, s.dl, seekSec)
	if err != nil {
		return err
	}
	if rate > 0 {
		s.rate = rate
	}
	s.proc = proc
	s.carryN = 0
	s.pos = frame
	return nil
}

func (s *ffmpegStream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *ffmpegStream) Close() error {
	s.once.Do(func() {
		if s.proc != nil {
			s.proc.close()
			s.proc = nil
		}
		s.dl.Close()
	})
	return nil
}
