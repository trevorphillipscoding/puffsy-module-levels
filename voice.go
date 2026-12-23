package main

import (
	"strconv"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// This file earns members XP for time in voice, by the rules in
// voicerules.go. It keeps who's in voice in the "in_voice" Collection.
//
// A member in voice has a document there, keyed by their ID:
//   - member, their ID;
//   - channel, the voice channel they're in;
//   - active_in, the same channel, only while they take part. A change looks
//     up two others by it, however full the channel is;
//   - since, when their stretch began, in Unix milliseconds, if one runs;
//   - doubted, only while a correction doubts that stretch.
//
// The document "correction" there isn't a member's. It holds when the last
// correction finished (at, in Unix milliseconds) and the AFK channel it saw
// (afk).
//
// On a member's document in "members", voice_day is the last day (UTC, in
// days since 1970) they earned XP in voice, and voice_minutes the minutes
// that did.

// correction is the ID of the document about the last correction.
const correction = "correction"

// setVoice puts what the rules keep about a member in their document.
func setVoice(doc *puffsy.Document, s voiceState) {
	doc.SetMember("member", s.Member)
	doc.SetString("channel", s.Channel.String())
	doc.Unset("active_in")
	if s.Active {
		doc.SetString("active_in", s.Channel.String())
	}
	doc.Unset("since")
	if !s.Since.IsZero() {
		doc.SetInt("since", s.Since.UnixMilli())
	}
	doc.Unset("doubted")
	if s.Doubted {
		doc.SetBool("doubted", true)
	}
}

// voiceIn reads it back: the zero voiceState from an empty document.
func voiceIn(doc *puffsy.Document) voiceState {
	var s voiceState
	s.Member, _ = doc.Member("member")
	channel, _ := doc.String("channel")
	s.Channel = readID(channel)
	_, s.Active = doc.String("active_in")
	if since, ok := doc.Int("since"); ok {
		s.Since = time.UnixMilli(since)
	}
	s.Doubted, _ = doc.Bool("doubted")
	return s
}

// moved hears that someone joined, left or moved in voice, or that their
// mute or deafen changed. It credits every stretch that ends with it.
func moved(e *puffsy.Event, v *puffsy.VoiceChange) error {
	if v.Bot {
		return nil
	}
	doc, err := e.Collection("in_voice").Get(v.MemberID.String())
	if err != nil {
		return err
	}
	was := voiceIn(doc)
	clock, err := voiceClockNow(e)
	if err != nil {
		return err
	}
	silent := v.SelfMuted || v.SelfDeafened || v.ModeratorMuted || v.ModeratorDeafened
	if v.ChannelID != 0 && !silent { // otherwise the AFK channel makes no difference
		if now, err := e.VoiceNow(); err == nil {
			clock.AFK = now.AFKChannelID
		}
	}
	channels := []puffsy.ID{was.Channel}
	if v.ChannelID != was.Channel {
		channels = append(channels, v.ChannelID)
	}
	var others []voiceState
	for _, channel := range channels {
		if channel == 0 {
			continue
		}
		// Two others are enough for the rules, and the member may be a third.
		docs, err := e.Collection("in_voice").Query(puffsy.ByString("active_in").Equals(channel.String()).Limit(3))
		if err != nil {
			return err
		}
		for _, doc := range docs {
			others = append(others, voiceIn(doc))
		}
	}
	out := voiceChanged(v, was, others, clock)

	// The picture is stored first, so that no minute is ever credited twice.
	if err := storeVoice(e, out); err != nil {
		return err
	}
	if len(out.Ended) == 0 {
		return nil
	}
	s, err := readSettings(e)
	if err != nil {
		return err
	}
	for _, stretch := range out.Ended {
		g := gain{member: stretch.Member, by: talking, where: was.Channel}
		g.count = func(doc *puffsy.Document) int64 { return countVoice(doc, stretch, s.voiceMinutes) * s.voice }
		if stretch.Member == v.MemberID {
			g.username = v.Username
			g.leaving = v.ChannelID == 0
		}
		// One member's failure doesn't cost the others their XP.
		if err2 := earn(e, s, g); err == nil {
			err = err2
		}
	}
	return err
}

// voiceBatch is the name of the batch that goes on with a correction. Its
// cursor is empty for more of the first look, and lookAgain for the second.
const (
	voiceBatch = "voice"
	lookAgain  = "again"
)

// voiceWrites is the most documents one step of a correction writes, well
// within the host calls one run may make.
const voiceWrites = 500

// correctVoice corrects the picture every hour, since some changes never
// arrive, and nor does anyone who was in voice already at install.
func correctVoice(f *puffsy.Firing) error {
	next, done, err := correctSome(f, "")
	if err != nil || done {
		return err
	}
	return f.StartBatch(voiceBatch, next)
}

// goOn runs a step of a batch. Each step of a correction looks again at
// who's in voice, and finds what the steps before it stored already right.
func goOn(b *puffsy.Batch) (next string, done bool, err error) {
	if b.Name != voiceBatch {
		return "", true, nil
	}
	return correctSome(b, b.Cursor)
}

// correctSome makes the picture match who's in voice now, or a good part of
// it when there's more to write than one run should. A step of a batch
// waits its turn behind every Event already in the queue, so the second look
// comes after any departure the first was ahead of.
func correctSome(c interface {
	caller
	VoiceNow() (*puffsy.VoiceNow, error)
}, cursor string) (next string, done bool, err error) {
	now, err := c.VoiceNow()
	if puffsy.IsCode(err, puffsy.CodeUnavailable) {
		return "", true, nil // not the same as nobody: leave it for the next hour
	}
	if err != nil {
		return "", false, err
	}
	clock, err := voiceClockNow(c)
	if err != nil {
		return "", false, err
	}
	kept, err := everyoneKept(c)
	if err != nil {
		return "", false, err
	}

	again := cursor == lookAgain
	out := voiceCorrected(kept, now, clock, again)
	more := len(out.Gone)+len(out.Keep) > voiceWrites
	if more {
		out.Gone = out.Gone[:min(len(out.Gone), voiceWrites)]
		out.Keep = out.Keep[:min(len(out.Keep), voiceWrites-len(out.Gone))]
	}
	if err := storeVoice(c, out); err != nil || more || again {
		return cursor, !more, err
	}
	doc := puffsy.NewDocument(correction)
	doc.SetInt("at", clock.At.UnixMilli())
	doc.SetString("afk", now.AFKChannelID.String())
	return lookAgain, !out.Again, c.Collection("in_voice").Put(doc)
}

// everyoneKept is everyone the Module thinks is in voice.
func everyoneKept(c caller) ([]voiceState, error) {
	var kept []voiceState
	query := puffsy.ByMember("member")
	for {
		docs, err := c.Collection("in_voice").Query(query)
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			kept = append(kept, voiceIn(doc))
		}
		if len(docs) < puffsy.MaxQueryResults {
			return kept, nil
		}
		query = puffsy.ByMember("member").GreaterThan(kept[len(kept)-1].Member)
	}
}

// storeVoice stores what the rules say to.
func storeVoice(c caller, out voiceOutcome) error {
	for _, s := range out.Keep {
		doc := puffsy.NewDocument(s.Member.String())
		setVoice(doc, s)
		if err := c.Collection("in_voice").Put(doc); err != nil {
			return err
		}
	}
	for _, member := range out.Gone {
		if err := c.Collection("in_voice").Delete(member.String()); err != nil {
			return err
		}
	}
	return nil
}

// day is the length of a day in UTC.
const day = 24 * time.Hour

// countVoice counts a stretch's minutes toward the most a member may earn
// XP for in a day, and returns how many do. Each minute counts toward the
// day it began on.
func countVoice(doc *puffsy.Document, stretch voiceStretch, most int64) int64 {
	var counted int64
	for start := stretch.From.UTC().Truncate(day); start.Before(stretch.To); start = start.Add(day) {
		before := voiceMinutesOn(doc, start)
		n := min(stretch.MinutesWithin(start, start.Add(day)), most-before)
		if n <= 0 {
			continue
		}
		doc.SetInt("voice_day", dayNumber(start))
		doc.SetInt("voice_minutes", before+n)
		counted += n
	}
	return counted
}

// voiceMinutesOn is how many minutes in voice have earned a member XP on
// t's day.
func voiceMinutesOn(doc *puffsy.Document, t time.Time) int64 {
	if on, _ := doc.Int("voice_day"); on != dayNumber(t) {
		return 0
	}
	minutes, _ := doc.Int("voice_minutes")
	return minutes
}

// voiceToday is a member's minutes in voice today that earn XP, those still
// running too, out of the most there can be. It's "" when voice earns none.
func voiceToday(c caller, s settings, doc *puffsy.Document) (string, error) {
	if s.voice == 0 || s.voiceMinutes == 0 || s.rate == 0 {
		return "", nil
	}
	clock, err := voiceClockNow(c)
	if err != nil {
		return "", err
	}
	in, err := c.Collection("in_voice").Get(doc.ID)
	if err != nil {
		return "", err
	}
	today := clock.At.UTC().Truncate(day)
	minutes := voiceMinutesOn(doc, today)
	if stretch, ok := voiceIn(in).soFar(clock); ok {
		minutes += stretch.MinutesWithin(today, today.Add(day))
	}
	return commas(min(minutes, s.voiceMinutes)) + " of " + commas(s.voiceMinutes) + " minutes", nil
}

func dayNumber(t time.Time) int64 { return t.Unix() / int64(day/time.Second) }

// voiceClockNow is the time, and what the last correction found out.
func voiceClockNow(c caller) (voiceClock, error) {
	clock := voiceClock{At: c.Now().Truncate(time.Millisecond)}
	doc, err := c.Collection("in_voice").Get(correction)
	if err != nil {
		return clock, err
	}
	if at, ok := doc.Int("at"); ok {
		clock.Checked = time.UnixMilli(at)
	}
	afk, _ := doc.String("afk")
	clock.AFK = readID(afk)
	return clock, nil
}

// readID reads an ID kept as text, or 0 when there's none.
func readID(text string) puffsy.ID {
	id, _ := strconv.ParseUint(text, 10, 64)
	return puffsy.ID(id)
}
