package main

import (
	"strconv"
	"strings"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// This file is how a Module announces something about a member: where, in
// which words, and what happens when Discord says no. It knows nothing
// about levels.

// The options of the "announce" Setting. What a Server Admin picked is
// stored as this text, so rewording one loses their pick.
const (
	whereItHappened = "Where it happened"
	oneChannel      = "One channel"
	off             = "Off"
)

// maxMessage is the most characters a message holds.
const maxMessage = 2000

// announcer is what announcing needs of any handler.
type announcer interface {
	LookUpMember(puffsy.ID) (*puffsy.ServerMember, error)
	SendMessage(channel puffsy.ID, content string) (puffsy.ID, error)
	Log(line string) error
}

// announce posts text, which is the "message" Setting's, about a member
// where the "announce" and "channel" Settings say; where is the channel it
// happened in. username may be empty. fill holds the Module's own
// placeholders, each followed by its value.
//
// An announcement that can't be posted is logged and dropped: whatever it's
// about is stored already and stands.
func announce(c announcer, s *puffsy.Settings, text string, member puffsy.ID, username string, where puffsy.ID, fill ...string) {
	switch pick, _ := s.Choice("announce"); pick {
	case off:
		return
	case oneChannel:
		channel, ok := s.Channel("channel")
		if !ok {
			return
		}
		where = channel
	}
	fill = append(fill, "{member}", puffsy.Mention(member))
	if strings.Contains(text, "{name}") {
		fill = append(fill, "{name}", nameOf(c, member, username))
	}
	// One pass, so a value that looks like a placeholder stays as it is.
	text = cut(strings.NewReplacer(fill...).Replace(text), maxMessage)
	if strings.TrimSpace(text) == "" {
		return
	}
	if _, err := c.SendMessage(where, text); err != nil {
		_ = c.Log("couldn't announce: " + err.Error())
	}
}

// nameOf is the name the Server sees for a member, as plain text: the
// username, or else a mention, when they can't be looked up.
func nameOf(c announcer, member puffsy.ID, username string) string {
	if m, err := c.LookUpMember(member); err == nil {
		return plain(m.DisplayName)
	}
	if username != "" {
		return plain(username)
	}
	return puffsy.Mention(member)
}

// plain is text a member chose, written so that Discord shows it as it is:
// it formats and links nothing, and mentions nobody.
func plain(text string) string {
	var b strings.Builder
	for _, r := range text {
		if strings.ContainsRune("\\*_~`|<>[]()#-", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
		if r == '@' {
			b.WriteRune('\u200b') // a zero-width space, which breaks a mention
		}
	}
	return strings.ReplaceAll(b.String(), "://", `\://`) // which would make a link
}

// cut is text held to most characters, ending in … when some are missing.
func cut(text string, most int) string {
	runes := []rune(text)
	if len(runes) <= most {
		return text
	}
	return string(runes[:most-1]) + "…"
}

// clamped is a whole-number Setting that has a default, or the nearest
// allowed value when it's outside its range: a Setting can't declare one.
func clamped(s *puffsy.Settings, name string, least, most int64) int64 {
	n, _ := s.Integer(name)
	return min(max(n, least), most)
}

// commas writes a whole number of 0 or more the way members see it, as in
// 1,234.
func commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
