package app

import (
	"strconv"
	"strings"
)

type pactlSinkInput struct {
	sinkIndex string
	corked    bool
	muted     bool
	zeroVol   bool
	pid       uint32
	mediaRole string
}

// parsePactlDefaultSink extracts the default sink name from `LC_ALL=C pactl info`.
func parsePactlDefaultSink(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "Default Sink:"); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// parsePactlShortSinks maps sink name -> sink index from `LC_ALL=C pactl list short sinks`.
func parsePactlShortSinks(out string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			m[fields[1]] = fields[0]
		}
	}
	return m
}

// resolvePactlSinkIndex resolves a deviceID (name or index) or default sink name
// to a PulseAudio/PipeWire sink index; returns "" when unknown.
func resolvePactlSinkIndex(deviceID, defaultSink string, sinks map[string]string) string {
	if deviceID != "" {
		if idx, ok := sinks[deviceID]; ok {
			return idx
		}
		for _, idx := range sinks {
			if idx == deviceID {
				return idx
			}
		}
	}
	if defaultSink != "" {
		if idx, ok := sinks[defaultSink]; ok {
			return idx
		}
	}
	return ""
}

// parsePactlSinkInputs parses `LC_ALL=C pactl list sink-inputs` output.
func parsePactlSinkInputs(out string) []pactlSinkInput {
	var inputs []pactlSinkInput
	var cur *pactlSinkInput
	inProps := false

	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Sink Input #") {
			inputs = append(inputs, pactlSinkInput{})
			cur = &inputs[len(inputs)-1]
			inProps = false
			continue
		}
		if cur == nil || trimmed == "" {
			continue
		}
		if trimmed == "Properties:" {
			inProps = true
			continue
		}
		if !inProps {
			switch {
			case strings.HasPrefix(trimmed, "Sink:"):
				cur.sinkIndex = strings.TrimSpace(strings.TrimPrefix(trimmed, "Sink:"))
			case strings.HasPrefix(trimmed, "Corked:"):
				cur.corked = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(trimmed, "Corked:")), "yes")
			case strings.HasPrefix(trimmed, "Mute:"):
				cur.muted = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(trimmed, "Mute:")), "yes")
			case strings.HasPrefix(trimmed, "Volume:"):
				cur.zeroVol = pactlVolumeLineIsZero(trimmed)
			}
			continue
		}
		// Properties section: key = "value"
		k, v, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), "\"")
		switch k {
		case "application.process.id":
			if n, err := strconv.ParseUint(v, 10, 32); err == nil {
				cur.pid = uint32(n)
			}
		case "media.role":
			cur.mediaRole = strings.ToLower(v)
		}
	}
	return inputs
}

// pactlVolumeLineIsZero reports whether a `Volume:` line lists at least one
// percentage and every percentage is 0%.
func pactlVolumeLineIsZero(line string) bool {
	found := false
	for _, tok := range strings.Fields(line) {
		tok = strings.TrimRight(tok, ",")
		if !strings.HasSuffix(tok, "%") {
			continue
		}
		num := strings.TrimSuffix(tok, "%")
		n, err := strconv.Atoi(num)
		if err != nil {
			continue
		}
		found = true
		if n > 0 {
			return false
		}
	}
	return found
}

// hasOtherLinuxAudio reports whether any sink-input represents another app
// actively playing non-silent, non-notification audio on targetSink (or any
// sink when targetSink == "").
func hasOtherLinuxAudio(inputs []pactlSinkInput, selfPID uint32, targetSink string) bool {
	for _, in := range inputs {
		if in.corked || in.muted || in.zeroVol {
			continue
		}
		if in.pid != 0 && in.pid == selfPID {
			continue
		}
		if in.mediaRole == "event" || in.mediaRole == "notification" {
			continue
		}
		if targetSink != "" && in.sinkIndex != "" && in.sinkIndex != targetSink {
			continue
		}
		return true
	}
	return false
}

// isRelevantPactlEvent reports whether a `pactl subscribe` line can affect
// sink-input playback state or default sink routing.
func isRelevantPactlEvent(line string) bool {
	return strings.Contains(line, "on sink-input") ||
		strings.Contains(line, "on server") ||
		strings.Contains(line, "on sink ")
}
