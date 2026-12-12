package app

import "strings"

// automationActionInfo is one of the app commands automationAction (and
// the socket's play_files) carries out, as the MCP server reads them from
// hello: a command added here works through an MCP server built before
// it, so the server is not rebuilt for each new command.
type automationActionInfo struct {
	Name  string `json:"name"`
	About string `json:"about"`
}

// automationActions lists every command, with what it takes and what it
// does outside the window. TestAutomationActionsListed keeps it in step
// with automationAction.
var automationActions = []automationActionInfo{
	{"navigate", "Open a page: page (one of app.pages), with id for playlist, album, artist, user and podcast, or query for search"},
	{"back", "Go back a page"},
	{"forward", "Go forward a page"},
	{"open_settings", "Open Settings"},
	{"close_settings", "Close Settings"},
	{"open_now_playing", "Open Now Playing (needs a loaded track)"},
	{"close_now_playing", "Close Now Playing"},
	{"open_queue", "Open Now Playing on its queue (needs a loaded track)"},
	{"set_desktop_lyrics", "Turn the desktop lyrics on or off (enabled); on puts a window on the desktop"},
	{"play_files", "Play local audio files (paths, absolute): makes sound, and on the user's Cloudy replaces its queue"},
	{"play_queue_item", "Play the queue entry at index (of app_state.queue): makes sound"},
	{"pause", "Pause"},
	{"resume", "Resume: makes sound"},
	{"next", "Next track: makes sound and, on the user's Cloudy, counts in their listening history"},
	{"previous", "Previous track: makes sound"},
	{"seek", "Seek the current track to position_ms"},
	{"set_volume", "Set the volume (volume, 0 to 1)"},
	{"show", "Show a window (window: main or lyrics), behind what the user works in unless focus"},
	{"hide", "Hide a window to the tray"},
	{"minimize", "Minimize a window"},
	{"restore", "Restore a window, without focus unless focus"},
	{"resize", "Resize a window's content to width × height DIPs"},
}

// automationActionNames is the command names, for an error naming them.
func automationActionNames() string {
	names := make([]string, len(automationActions))
	for i, a := range automationActions {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// automationPageNames is the pages navigate opens, without the gaps.
func automationPageNames() []string {
	var names []string
	for _, p := range automationPages {
		if p != "" {
			names = append(names, p)
		}
	}
	return names
}
