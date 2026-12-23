package main

import (
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// The rules for which time in voice counts. This file knows nothing of how
// the Module stores things, and other first-party Modules have a copy of it
// and its tests: a fix here belongs in each of them.
//
// Someone takes part while they're in a voice channel other than the AFK
// channel, and neither muted nor deafened, by themselves or a moderator.
// Bots never do. Someone's time counts while they and at least one other
// member take part in the same channel. That's a stretch, and it earns its
// whole minutes when it ends.
//
// The Module keeps one voiceState for each member in voice, and stores what
// a voiceOutcome tells it to.

// voiceTrust is how long a stretch is believed without hearing about it.
// The correction confirms every stretch each hour, so more than this means
// the Install was paused or puffsy was away, and nobody knows who came and
// went meanwhile. It leaves room for a correction or two that couldn't run.
const voiceTrust = 3 * time.Hour

// voiceState is what the Module keeps about a member in voice.
type voiceState struct {
	Member  puffsy.ID
	Channel puffsy.ID // zero: not in voice
	Active  bool      // they take part: not muted, deafened or AFK
	Since   time.Time // when their stretch began, or zero while none runs
}

// voiceClock is when something is happening, and what's known by then.
type voiceClock struct {
	At      time.Time // now, not the time a Firing was meant for
	Checked time.Time // the last voiceCorrected, or zero before the first
	AFK     puffsy.ID // the Server's AFK channel, or zero for none
}

// voiceOutcome is what the Module should do. Anyone it doesn't name stays as
// they are.
type voiceOutcome struct {
	Keep  []voiceState   // store these, replacing what's kept about them
	Gone  []puffsy.ID    // forget these: they aren't in voice
	Ended []voiceStretch // credit these
}

// voiceStretch is time that counts.
type voiceStretch struct {
	Member   puffsy.ID
	From, To time.Time
}

// Minutes is how many whole minutes the stretch earns.
func (s voiceStretch) Minutes() int64 { return max(int64(s.To.Sub(s.From)/time.Minute), 0) }

// MinutesWithin is how many of the stretch's whole minutes began at from or
// later, and before to. Over spans that follow each other, such as days,
// they add up to Minutes.
func (s voiceStretch) MinutesWithin(from, to time.Time) int64 {
	return max(s.begunBefore(to)-s.begunBefore(from), 0)
}

// begunBefore is how many of the stretch's whole minutes began before t.
func (s voiceStretch) begunBefore(t time.Time) int64 {
	if !t.After(s.From) {
		return 0
	}
	return min(int64((t.Sub(s.From)-1)/time.Minute)+1, s.Minutes())
}

// voiceChanged is what follows from a VoiceChange. was is what's kept about
// that member, or the zero voiceState. others are the other members kept in
// the channel they were in and the one they're in now. Two who take part
// from each channel are enough: only the last one left, or the one who was
// waiting for company, is affected by someone else's change.
func voiceChanged(v *puffsy.VoiceChange, was voiceState, others []voiceState, clock voiceClock) voiceOutcome {
	var out voiceOutcome
	if v.Bot {
		return out
	}
	is := voiceState{
		Member:  v.MemberID,
		Channel: v.ChannelID,
		Active: takesPart(v.ChannelID, clock.AFK, v.Bot,
			v.SelfMuted || v.SelfDeafened || v.ModeratorMuted || v.ModeratorDeafened),
		Since: was.Since,
	}
	active := map[puffsy.ID]int{} // how many take part in each channel, now
	if is.Active {
		active[is.Channel]++
	}
	for _, o := range others {
		if o.Active && o.Member != is.Member {
			active[o.Channel]++
		}
	}

	out.settle(&is, active, clock)
	switch {
	case is.Channel != 0 && !is.same(was):
		out.Keep = append(out.Keep, is)
	case is.Channel == 0 && was.Channel != 0:
		out.Gone = append(out.Gone, is.Member)
	}
	for _, o := range others {
		if o.Member == is.Member || o.Channel != was.Channel && o.Channel != is.Channel {
			continue
		}
		before := o
		out.settle(&o, active, clock)
		if !o.same(before) {
			out.Keep = append(out.Keep, o)
		}
	}
	return out
}

// settle starts or ends s's stretch, by how many take part in each channel.
func (out *voiceOutcome) settle(s *voiceState, active map[puffsy.ID]int, clock voiceClock) {
	counts := s.Active && active[s.Channel] > 1
	switch {
	case counts && s.Since.IsZero():
		s.Since = clock.At
	case !counts && !s.Since.IsZero():
		if stretch, ok := s.soFar(clock); ok {
			out.Ended = append(out.Ended, stretch)
		}
		s.Since = time.Time{}
	}
}

// voiceCorrected makes the picture match who's in voice now, for changes the
// Module never heard of. kept is everyone it keeps. A stretch goes on only
// for someone who's still where they were and still has company. Any other
// ended when nobody was listening, so it earns nothing, and Ended is empty.
//
// Don't call it when VoiceNow is unavailable: that isn't the same as nobody
// being in voice.
func voiceCorrected(kept []voiceState, now *puffsy.VoiceNow, clock voiceClock) voiceOutcome {
	was := make(map[puffsy.ID]voiceState, len(kept))
	for _, s := range kept {
		was[s.Member] = s
	}
	active := map[puffsy.ID]int{}
	var in []voiceState
	for _, m := range now.Members {
		if m.Bot {
			continue
		}
		s := voiceState{
			Member:  m.MemberID,
			Channel: m.ChannelID,
			Active: takesPart(m.ChannelID, now.AFKChannelID, m.Bot,
				m.SelfMuted || m.SelfDeafened || m.ModeratorMuted || m.ModeratorDeafened),
		}
		if s.Active {
			active[s.Channel]++
		}
		in = append(in, s)
	}

	var out voiceOutcome
	for _, s := range in {
		before := was[s.Member]
		delete(was, s.Member)
		if s.Active && active[s.Channel] > 1 {
			s.Since = clock.At
			if _, ok := before.soFar(clock); ok && before.Channel == s.Channel {
				s.Since = before.Since
			}
		}
		if !s.same(before) {
			out.Keep = append(out.Keep, s)
		}
	}
	for _, s := range kept { // in order, unlike the map
		if _, left := was[s.Member]; left {
			out.Gone = append(out.Gone, s.Member)
		}
	}
	return out
}

// soFar is the stretch s has running, as if it ended now, and false when
// there's none or it's gone too long without being confirmed.
func (s voiceState) soFar(clock voiceClock) (voiceStretch, bool) {
	confirmed := s.Since
	if clock.Checked.After(confirmed) {
		confirmed = clock.Checked
	}
	if s.Since.IsZero() || clock.At.Sub(confirmed) > voiceTrust {
		return voiceStretch{}, false
	}
	return voiceStretch{Member: s.Member, From: s.Since, To: clock.At}, true
}

func (s voiceState) same(o voiceState) bool {
	return s.Member == o.Member && s.Channel == o.Channel && s.Active == o.Active && s.Since.Equal(o.Since)
}

// takesPart is whether someone in channel takes part. silent is whether
// they're muted or deafened, by anyone.
func takesPart(channel, afk puffsy.ID, bot, silent bool) bool {
	return !bot && channel != 0 && channel != afk && !silent
}
