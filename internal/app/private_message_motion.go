package app

import (
	"crypto/sha256"
	"encoding/json"
	"strings"

	"netease-music-mygo/internal/netease"
)

// IDs are authoritative; ID-less messages use the merge's time/from/raw identity.
// Hashing raw keeps UI keys bounded without putting message text in diagnostics.
type privateMessageIdentity struct {
	id, time, from int64
	local          uint64
	raw            [32]byte
}

func privateMessageID(msg netease.PrivateMessage) privateMessageIdentity {
	if msg.ID != 0 {
		return privateMessageIdentity{id: msg.ID}
	}
	return privateMessageIdentity{time: msg.Time, from: msg.From.UserID, raw: sha256.Sum256([]byte(msg.Raw))}
}

type privateSendReveal struct {
	before map[privateMessageIdentity]bool
	text   string
}

func newPrivateSendReveal(chat *privateChat, text string) *privateSendReveal {
	if !chat.loaded {
		return nil // an incomplete baseline cannot distinguish old messages
	}
	// A refresh in flight keeps its loaded baseline: the next Send may already
	// start while the previous Send's history confirmation is still pending.
	r := &privateSendReveal{before: map[privateMessageIdentity]bool{}, text: text}
	for _, msg := range chat.messages {
		r.before[privateMessageID(msg)] = true
	}
	for _, out := range chat.outgoing {
		if out.confirmed != nil {
			r.before[*out.confirmed] = true
		}
	}
	return r
}

func (r *privateSendReveal) confirmed(messages []netease.PrivateMessage, self int64, claimed map[privateMessageIdentity]bool) *privateMessageIdentity {
	if r == nil {
		return nil
	}
	var found *privateMessageIdentity
	for _, msg := range messages {
		key := privateMessageID(msg)
		if msg.From.UserID != self || r.before[key] || claimed[key] || msg.Content().Media != nil {
			continue
		}
		var body struct {
			Text string `json:"msg"`
		}
		if json.Unmarshal([]byte(msg.Raw), &body) != nil || strings.TrimSpace(body.Text) != strings.TrimSpace(r.text) {
			continue
		}
		if found != nil && *found != key {
			return nil // multiple matching outgoing messages are ambiguous
		}
		found = &key
	}
	return found
}
