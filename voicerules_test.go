package main

import (
	"slices"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// These tests cover voicerules.go alone, so they can be copied along with
// it. A room is the smallest Module that keeps what the rules hand back.

const (
	den    puffsy.ID = 501
	attic  puffsy.ID = 502
	afkden puffsy.ID = 503

	ann puffsy.ID = 11
	ben puffsy.ID = 12
	cat puffsy.ID = 13
	dee puffsy.ID = 14
	bot puffsy.ID = 99
)

var noon = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// room keeps what the rules say to keep, and adds up the minutes earned.
type room struct {
	t       *testing.T
	now     time.Time
	checked time.Time
	afk     puffsy.ID
	kept    map[puffsy.ID]voiceState
	ended   []voiceStretch
	// few passes the rules only two of the others in each channel, as a
	// Module that doesn't read a whole channel does.
	few bool
}

func newRoom(t *testing.T) *room {
	return &room{t: t, now: noon, checked: noon, afk: afkden, kept: map[puffsy.ID]voiceState{}}
}

func (r *room) passes(d time.Duration) { r.now = r.now.Add(d) }

func (r *room) clock() voiceClock { return voiceClock{At: r.now, Checked: r.checked, AFK: r.afk} }

func (r *room) apply(o voiceOutcome) {
	for _, s := range o.Keep {
		r.kept[s.Member] = s
	}
	for _, id := range o.Gone {
		delete(r.kept, id)
	}
	r.ended = append(r.ended, o.Ended...)
}

func (r *room) hears(v puffsy.VoiceChange) voiceOutcome {
	was := r.kept[v.MemberID]
	var others []voiceState
	seen := map[puffsy.ID]int{}
	for _, id := range r.members() {
		s := r.kept[id]
		if id == v.MemberID || s.Channel != was.Channel && s.Channel != v.ChannelID {
			continue
		}
		if r.few && (!s.Active || seen[s.Channel] == 2) {
			continue
		}
		seen[s.Channel]++
		others = append(others, s)
	}
	o := voiceChanged(&v, was, others, r.clock())
	r.apply(o)
	return o
}

func (r *room) members() []puffsy.ID {
	var ids []puffsy.ID
	for id := range r.kept {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func (r *room) joins(channel puffsy.ID, ids ...puffsy.ID) {
	for _, id := range ids {
		r.hears(puffsy.VoiceChange{MemberID: id, ChannelID: channel})
	}
}

func (r *room) leaves(ids ...puffsy.ID) { r.joins(0, ids...) }

// corrects is the hourly correction, with exactly these people in voice and
// no Event waiting: both its looks. It returns the first one's outcome.
func (r *room) corrects(in ...puffsy.VoiceMember) voiceOutcome {
	o := r.looks(false, in...)
	if o.Again {
		r.looks(true, in...)
	}
	return o
}

// looks is one look of a correction. An Event delivered after the first and
// before the second was waiting in the queue.
func (r *room) looks(again bool, in ...puffsy.VoiceMember) voiceOutcome {
	var kept []voiceState
	for _, id := range r.members() {
		kept = append(kept, r.kept[id])
	}
	o := voiceCorrected(kept, &puffsy.VoiceNow{Members: in, AFKChannelID: r.afk}, r.clock(), again)
	r.apply(o)
	if !again {
		r.checked = r.now
	}
	return o
}

func in(channel puffsy.ID, ids ...puffsy.ID) []puffsy.VoiceMember {
	var out []puffsy.VoiceMember
	for _, id := range ids {
		out = append(out, puffsy.VoiceMember{MemberID: id, ChannelID: channel})
	}
	return out
}

func (r *room) expectMinutes(want map[puffsy.ID]int64) {
	r.t.Helper()
	got := map[puffsy.ID]int64{}
	for _, s := range r.ended {
		got[s.Member] += s.Minutes()
	}
	for _, id := range []puffsy.ID{ann, ben, cat, dee, bot} {
		if got[id] != want[id] {
			r.t.Errorf("member %d earned %d minutes, want %d", id, got[id], want[id])
		}
	}
}

func TestVoiceTimeCountsWhileTwoOrMoreAreTogether(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann)
	r.passes(10 * time.Minute) // alone
	r.joins(den, ben)
	r.passes(20 * time.Minute)
	r.leaves(ann)
	r.passes(30 * time.Minute) // ben alone
	r.leaves(ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 20, ben: 20})
	if len(r.kept) != 0 {
		t.Errorf("still keeps %v after everyone left", r.kept)
	}
}

func TestVoiceTimeGoesOnWhileCompanyRemains(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben, cat)
	r.passes(10 * time.Minute)
	r.leaves(ben)
	r.passes(10 * time.Minute)
	r.leaves(cat, ann)
	r.expectMinutes(map[puffsy.ID]int64{ann: 20, ben: 10, cat: 20})
}

func TestMutedAndDeafenedMembersNeitherEarnNorCountAsCompany(t *testing.T) {
	for name, quiet := range map[string]puffsy.VoiceChange{
		"muted themselves":       {SelfMuted: true},
		"deafened themselves":    {SelfDeafened: true},
		"muted by a moderator":   {ModeratorMuted: true},
		"deafened by moderators": {ModeratorDeafened: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRoom(t)
			r.joins(den, ann, ben)
			r.passes(10 * time.Minute)
			quiet.MemberID, quiet.ChannelID = ben, den
			r.hears(quiet)
			r.passes(10 * time.Minute)
			r.joins(den, ben) // no longer
			r.passes(5 * time.Minute)
			r.leaves(ann, ben)
			r.expectMinutes(map[puffsy.ID]int64{ann: 15, ben: 15})
		})
	}
}

func TestSomeoneWhoJoinsMutedStartsWhenTheyUnmute(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann)
	r.hears(puffsy.VoiceChange{MemberID: ben, ChannelID: den, SelfMuted: true})
	r.passes(10 * time.Minute)
	r.joins(den, ben)
	r.passes(3 * time.Minute)
	r.leaves(ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 3, ben: 3})
}

func TestTheAFKChannelEarnsNothing(t *testing.T) {
	r := newRoom(t)
	r.joins(afkden, ann, ben)
	r.passes(time.Hour)
	r.leaves(ann, ben)
	r.expectMinutes(nil)

	r.joins(den, ann, ben)
	r.passes(10 * time.Minute)
	r.joins(afkden, ben) // Discord moves an idle member
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestAServerWithoutAnAFKChannel(t *testing.T) {
	r := newRoom(t)
	r.afk = 0
	r.joins(afkden, ann, ben)
	r.passes(5 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 5, ben: 5})
}

func TestBotsNeitherEarnNorCountAsCompany(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann)
	r.hears(puffsy.VoiceChange{MemberID: bot, ChannelID: den, Bot: true})
	r.passes(10 * time.Minute)
	r.hears(puffsy.VoiceChange{MemberID: bot, Bot: true})
	r.leaves(ann)
	r.expectMinutes(nil)

	r.corrects(append(in(den, ann), puffsy.VoiceMember{MemberID: bot, ChannelID: den, Bot: true})...)
	r.passes(10 * time.Minute)
	r.leaves(ann)
	r.expectMinutes(nil)
	if _, ok := r.kept[bot]; ok {
		t.Error("keeps a bot")
	}
}

func TestMovingChecksBothChannels(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.joins(attic, cat)
	r.passes(10 * time.Minute)
	r.joins(attic, ben) // leaves ann alone, and joins cat
	r.passes(5 * time.Minute)
	r.leaves(ann, ben, cat)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 15, cat: 5})
}

func TestMovingToAnEmptyChannelEndsTheStretch(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(10 * time.Minute)
	r.joins(attic, ben)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestHearingTheSameThingTwiceChangesNothing(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(10 * time.Minute)
	again := r.hears(puffsy.VoiceChange{MemberID: ben, ChannelID: den})
	if len(again.Keep)+len(again.Gone)+len(again.Ended) != 0 {
		t.Errorf("a repeat gave %+v, want nothing to do", again)
	}
	r.leaves(ben, ben)
	r.leaves(cat) // never heard of
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestOnlyWholeMinutesCount(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(59 * time.Second)
	r.leaves(ben)
	r.expectMinutes(nil)
	r.joins(den, ben)
	r.passes(2*time.Minute + 59*time.Second)
	r.leaves(ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 2, ben: 2})
}

// Two others from each channel are enough for the rules, so a Module needn't
// read everyone in a full channel at every change.
func TestTwoOthersFromEachChannelAreEnough(t *testing.T) {
	for _, few := range []bool{false, true} {
		r := newRoom(t)
		r.few = few
		r.joins(den, ann, ben, cat, dee)
		r.passes(10 * time.Minute)
		r.joins(attic, dee)
		r.passes(10 * time.Minute)
		r.joins(attic, cat)
		r.passes(10 * time.Minute)
		r.leaves(ben)
		r.passes(10 * time.Minute)
		r.leaves(ann, cat, dee)
		r.expectMinutes(map[puffsy.ID]int64{ann: 30, ben: 30, cat: 40, dee: 30})
	}
}

func TestTheCorrectionStartsPeopleItNeverHeardOf(t *testing.T) {
	r := newRoom(t)
	r.corrects(in(den, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestTheCorrectionLeavesARightPictureAlone(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.hears(puffsy.VoiceChange{MemberID: cat, ChannelID: den, SelfMuted: true})
	r.passes(time.Hour)
	o := r.corrects(append(in(den, ann, ben), puffsy.VoiceMember{MemberID: cat, ChannelID: den, SelfMuted: true})...)
	if len(o.Keep)+len(o.Gone)+len(o.Ended) != 0 {
		t.Errorf("got %+v, want nothing to do", o)
	}
	r.passes(time.Hour)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 120, ben: 120})
}

func TestAStretchThatEndedUnnoticedEarnsNothing(t *testing.T) {
	quiet := func(id puffsy.ID) puffsy.VoiceMember {
		return puffsy.VoiceMember{MemberID: id, ChannelID: den, SelfMuted: true}
	}
	for name, now := range map[string][]puffsy.VoiceMember{
		"everyone left":           nil,
		"one left":                in(den, ann),
		"one muted":               append(in(den, ann), quiet(ben)),
		"both moved, apart":       append(in(den, ann), in(attic, ben)...),
		"both went AFK":           in(afkden, ann, ben),
		"the other became others": in(attic, ben),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRoom(t)
			r.joins(den, ann, ben)
			r.passes(40 * time.Minute)
			r.corrects(now...)
			r.passes(10 * time.Minute)
			r.leaves(ann, ben)
			r.expectMinutes(nil)
		})
	}
}

func TestSomeoneFoundElsewhereStartsOver(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.corrects(in(attic, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

// While an Install is paused or puffsy is down, nothing is heard and nothing
// is corrected. Someone in voice before and after may have been away between.
func TestTimeNobodyCheckedForHoursEarnsNothing(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben, cat)
	r.passes(72 * time.Hour)
	r.leaves(cat) // before the first correction after the pause
	r.expectMinutes(nil)
	r.corrects(in(den, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestACorrectionThatComesLateCostsNothing(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(90 * time.Minute) // half an hour late
	r.corrects(in(den, ann, ben)...)
	r.passes(90 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 180, ben: 180})
}

// Who came and went in the hours between is anyone's guess, so nobody is
// credited for them, whether a correction or a departure comes next.
func TestAMissedCorrectionEndsTheTrust(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben, cat)
	r.passes(2 * time.Hour) // the one after the first hour never ran
	r.leaves(cat)
	r.expectMinutes(nil)
	r.corrects(in(den, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestAStretchHeardSinceTheLastCorrectionIsTrusted(t *testing.T) {
	r := newRoom(t)
	r.passes(72 * time.Hour) // resumed, and not corrected yet
	r.joins(den, ann, ben)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestAStretchStillRunningCanBeCountedSoFar(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann)
	if _, ok := r.kept[ann].soFar(r.clock()); ok {
		t.Error("someone alone has a stretch running")
	}
	r.joins(den, ben)
	r.passes(7*time.Minute + 30*time.Second)
	s, ok := r.kept[ann].soFar(r.clock())
	if !ok || s.Member != ann || s.Minutes() != 7 {
		t.Errorf("so far: %+v, %v, want ann's 7 minutes", s, ok)
	}
	r.passes(72 * time.Hour)
	if _, ok := r.kept[ann].soFar(r.clock()); ok {
		t.Error("a stretch nobody checked for days counts")
	}
}

// A stretch over midnight, or over an hour, is shared out by when each of
// its minutes began, and nothing is lost between.
func TestMinutesWithinASpan(t *testing.T) {
	midnight := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	s := voiceStretch{Member: ann, From: midnight.Add(-150 * time.Second), To: midnight.Add(150*time.Second + 59*time.Second)}
	day := 24 * time.Hour
	for _, c := range []struct {
		name     string
		from, to time.Time
		want     int64
	}{
		{"the day before", midnight.Add(-day), midnight, 3},
		{"the day after", midnight, midnight.Add(day), 2},
		{"both", midnight.Add(-day), midnight.Add(day), 5},
		{"before it began", midnight.Add(-day), midnight.Add(-time.Hour), 0},
		{"after it ended", midnight.Add(time.Hour), midnight.Add(day), 0},
		{"from its first moment", s.From, s.From.Add(time.Minute), 1},
		{"no time at all", midnight, midnight, 0},
	} {
		if got := s.MinutesWithin(c.from, c.to); got != c.want {
			t.Errorf("%s: %d minutes, want %d", c.name, got, c.want)
		}
	}
	if s.Minutes() != 5 {
		t.Errorf("in all: %d minutes, want 5", s.Minutes())
	}
}

// An Event can still be waiting in the Install's queue when a correction
// runs: VoiceNow has the change already. The Event comes before the second
// look, and credits the stretch once, for whoever it leaves alone too.
func TestAChangeStillWaitingAtTheCorrectionIsCredited(t *testing.T) {
	for name, c := range map[string]struct {
		now   []puffsy.VoiceMember
		event puffsy.VoiceChange
	}{
		"left":     {in(den, ann), puffsy.VoiceChange{}},
		"moved":    {append(in(den, ann), in(attic, ben)...), puffsy.VoiceChange{ChannelID: attic}},
		"went AFK": {append(in(den, ann), in(afkden, ben)...), puffsy.VoiceChange{ChannelID: afkden}},
		"muted": {append(in(den, ann), puffsy.VoiceMember{MemberID: ben, ChannelID: den, SelfMuted: true}),
			puffsy.VoiceChange{ChannelID: den, SelfMuted: true}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRoom(t)
			r.joins(den, ann, ben)
			r.passes(40 * time.Minute)
			if o := r.looks(false, c.now...); !o.Again {
				t.Error("isn't to look again")
			}
			c.event.MemberID = ben
			r.hears(c.event)
			r.expectMinutes(map[puffsy.ID]int64{ann: 40, ben: 40})

			r.looks(true, c.now...)
			r.hears(c.event) // delivered twice
			r.passes(10 * time.Minute)
			r.corrects(c.now...)
			r.leaves(ann, ben)
			r.expectMinutes(map[puffsy.ID]int64{ann: 40, ben: 40})
		})
	}
}

func TestEveryoneLeavingAtTheCorrectionIsCredited(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben, cat)
	r.passes(40 * time.Minute)
	r.looks(false)
	r.leaves(cat, ann, ben)
	r.looks(true)
	r.expectMinutes(map[puffsy.ID]int64{ann: 40, ben: 40, cat: 40})
	if len(r.kept) != 0 {
		t.Errorf("still keeps %v after everyone left", r.kept)
	}
}

func TestMovingTogetherAtTheCorrectionIsCredited(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.looks(false, in(attic, ann, ben)...)
	r.joins(attic, ann, ben)
	r.looks(true, in(attic, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 50, ben: 50})
}

// Leaving and coming back were both waiting, so the correction saw nothing
// wrong; or only leaving was, and they came back after it.
func TestSomeoneWhoCameBackAtTheCorrectionIsCreditedForBoth(t *testing.T) {
	for name, now := range map[string][]puffsy.VoiceMember{
		"before it": in(den, ann, ben),
		"after it":  in(den, ann),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRoom(t)
			r.joins(den, ann, ben)
			r.passes(40 * time.Minute)
			r.looks(false, now...)
			r.leaves(ben)
			r.joins(den, ben)
			r.looks(true, in(den, ann, ben)...)
			r.passes(10 * time.Minute)
			r.leaves(ann, ben)
			r.expectMinutes(map[puffsy.ID]int64{ann: 50, ben: 50})
		})
	}
}

// The Firing came twice, and ben left before the first and was back by the
// second, with both Events still waiting.
func TestComingBackBetweenRepeatedFirstLooksIsCreditedForBoth(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.looks(false, in(den, ann)...)
	r.looks(false, in(den, ann, ben)...)
	r.leaves(ben)
	r.joins(den, ben)
	r.looks(true, in(den, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 50, ben: 50})
}

// A move to other company goes on as one stretch, and once it's heard of,
// there's nothing left to doubt.
func TestMovingToOtherCompanyAtTheCorrectionGoesOn(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.joins(attic, cat)
	r.passes(40 * time.Minute)
	now := append(in(den, ann), in(attic, ben, cat)...)
	r.looks(false, now...)
	r.joins(attic, ben)
	r.looks(true, now...)
	r.passes(10 * time.Minute)
	r.leaves(ben, ann, cat)
	r.expectMinutes(map[puffsy.ID]int64{ann: 40, ben: 50, cat: 10})
}

func TestNewCompanyAfterALateDepartureStartsAStretchWithoutDoubt(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.looks(false, in(den, ann)...)
	r.leaves(ben)
	r.joins(den, cat)
	r.passes(time.Minute)
	if s, ok := r.kept[ann].soFar(r.clock()); !ok || s.Minutes() != 1 {
		t.Errorf("ann has %+v, %v so far, want a minute with cat", s, ok)
	}
	r.looks(true, in(den, ann, cat)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, cat)
	r.expectMinutes(map[puffsy.ID]int64{ann: 51, ben: 40, cat: 11})
}

// The Event that ben left never comes, and ben is back by the second look.
// Being where they were doesn't bring back the time in between.
func TestComingBackDoesntSettleADoubt(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.looks(false, in(den, ann)...)
	r.joins(den, ben)
	r.looks(true, in(den, ann, ben)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestCompanyThatStaysIsntTouchedByALateDeparture(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben, cat)
	r.passes(40 * time.Minute)
	r.looks(false, in(den, ann, cat)...)
	r.leaves(ben)
	r.looks(true, in(den, ann, cat)...)
	r.passes(10 * time.Minute)
	r.leaves(ann, cat)
	r.expectMinutes(map[puffsy.ID]int64{ann: 50, ben: 40, cat: 50})
}

// By the second look someone else has left, and it's their Event that waits.
// Someone new has come too.
func TestTheSecondLookSettlesOnlyWhatTheFirstDoubted(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.joins(attic, cat, dee)
	r.passes(40 * time.Minute)
	r.looks(false, append(in(den, ann, ben), in(attic, cat)...)...) // dee left unnoticed
	r.looks(true, append(in(den, ann), in(attic, cat)...)...)
	r.leaves(ben)
	r.passes(10 * time.Minute)
	r.leaves(ann, cat)
	r.expectMinutes(map[puffsy.ID]int64{ann: 40, ben: 40})
}

func TestARepeatedLookChangesNothing(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.joins(attic, cat, dee)
	r.passes(40 * time.Minute)
	now := append(in(den, ann), in(attic, cat)...)
	r.looks(false, now...)
	if o := r.looks(false, now...); len(o.Keep)+len(o.Gone)+len(o.Ended) != 0 || !o.Again {
		t.Errorf("a repeated first look gave %+v, want only to look again", o)
	}
	r.leaves(ben) // dee's Event never comes
	r.looks(true, now...)
	if o := r.looks(true, now...); len(o.Keep)+len(o.Gone)+len(o.Ended) != 0 || o.Again {
		t.Errorf("a repeated second look gave %+v, want nothing to do", o)
	}
	r.leaves(dee) // too late
	r.expectMinutes(map[puffsy.ID]int64{ann: 40, ben: 40})
}

// The second look couldn't run, so the next hour's correction settles it.
func TestADoubtLeftOverIsSettledByTheNextCorrection(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.looks(false, in(den, ann)...)
	r.passes(time.Hour)
	r.corrects(in(den, ann)...)
	r.joins(den, ben)
	r.passes(10 * time.Minute)
	r.leaves(ann, ben)
	r.expectMinutes(map[puffsy.ID]int64{ann: 10, ben: 10})
}

func TestADepartureWaitingAfterAPauseEarnsNothing(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(72 * time.Hour)
	r.looks(false, in(den, ann)...)
	r.leaves(ben)
	r.looks(true, in(den, ann)...)
	r.expectMinutes(nil)
}

func TestAStretchInDoubtIsntCountedSoFar(t *testing.T) {
	r := newRoom(t)
	r.joins(den, ann, ben)
	r.passes(40 * time.Minute)
	r.looks(false, in(den, ann)...)
	for _, id := range []puffsy.ID{ann, ben} {
		if s, ok := r.kept[id].soFar(r.clock()); ok {
			t.Errorf("%d has %d minutes so far, want none while in doubt", id, s.Minutes())
		}
	}
}
