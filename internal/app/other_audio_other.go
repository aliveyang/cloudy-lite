//go:build !windows

package app

const otherAudioSupported = false

func startOtherAudioMonitor(string, func(bool)) otherAudioMonitor { return nil }
