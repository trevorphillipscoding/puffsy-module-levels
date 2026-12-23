package main

import (
	"strings"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
	"github.com/trevorphillipscoding/puffsy-sdk/sdktest"
)

const (
	booth  puffsy.ID = 301 // voice channels
	garden puffsy.ID = 302
	asleep puffsy.ID = 303 // the AFK channel, where a test sets one
	linus  puffsy.ID = 45
)

// voiceLevels is levels at noon UTC, so that no stretch crosses into
// another day by accident.
func voiceLevels(t *testing.T) *sdktest.Host {
	t.Helper()
	h := levels(t)
	h.SetMember(puffsy.ServerMember{ID: linus, Username: "linus", DisplayName: "Linus"})
	for _, ch := range []puffsy.ID{booth, garden, asleep} {
		h.AddChannel(ch) // each has a chat, whoever's in it
	}
	untilTheClockSays(h, 12)
	return h
}

// untilTheClockSays lets time pass until it's next this hour in UTC.
func untilTheClockSays(h *sdktest.Host, hour int) {
	now := h.Now().UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	h.TimePasses(next.Sub(now))
}

// hears delivers a voice change.
func hears(t *testing.T, h *sdktest.Host, v puffsy.VoiceChange) sdktest.Result {
	t.Helper()
	v.Username = "user" + v.MemberID.String()
	return ok(t, h.DeliverVoiceChange(v))
}

// joins delivers members joining a voice channel, or moving to it.
func joins(t *testing.T, h *sdktest.Host, channel puffsy.ID, members ...puffsy.ID) (last sdktest.Result) {
	t.Helper()
	for _, m := range members {
		last = hears(t, h, puffsy.VoiceChange{MemberID: m, ChannelID: channel})
	}
	return last
}

// hangsUp delivers members leaving voice.
func hangsUp(t *testing.T, h *sdktest.Host, members ...puffsy.ID) sdktest.Result {
	t.Helper()
	return joins(t, h, 0, members...)
}

func TestTimeInVoiceTogetherEarnsXP(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada)
	h.TimePasses(10 * time.Minute) // alone
	joins(t, h, booth, grace)
	h.TimePasses(5*time.Minute + 59*time.Second)
	hangsUp(t, h, grace)
	expectXP(t, h, ada, 50)
	expectXP(t, h, grace, 50)
	h.TimePasses(10 * time.Minute) // alone again
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 50)
}

func TestSilentMembersNeitherEarnNorCountAsCompany(t *testing.T) {
	for name, silent := range map[string]puffsy.VoiceChange{
		"muted themselves":        {SelfMuted: true},
		"deafened themselves":     {SelfDeafened: true},
		"muted by a moderator":    {ModeratorMuted: true},
		"deafened by a moderator": {ModeratorDeafened: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := voiceLevels(t)
			joins(t, h, booth, ada, grace)
			h.TimePasses(3 * time.Minute)
			silent.MemberID, silent.ChannelID = grace, booth
			hears(t, h, silent)
			expectXP(t, h, ada, 30)
			expectXP(t, h, grace, 30)
			h.TimePasses(10 * time.Minute)
			joins(t, h, booth, grace) // heard again
			h.TimePasses(2 * time.Minute)
			hangsUp(t, h, ada)
			expectXP(t, h, ada, 50)
			expectXP(t, h, grace, 50)
		})
	}
}

func TestBotsAreNoCompany(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada)
	hears(t, h, puffsy.VoiceChange{MemberID: robot, ChannelID: booth, Bot: true})
	h.TimePasses(10 * time.Minute)
	hears(t, h, puffsy.VoiceChange{MemberID: robot, Bot: true})
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 0)
}

func TestNobodyEarnsXPInTheAFKChannel(t *testing.T) {
	h := voiceLevels(t)
	h.SetAFKChannel(asleep)
	joins(t, h, asleep, ada, grace)
	h.TimePasses(10 * time.Minute)
	hangsUp(t, h, ada, grace)
	expectXP(t, h, ada, 0)

	joins(t, h, booth, ada, grace)
	h.TimePasses(4 * time.Minute)
	joins(t, h, asleep, grace) // Discord moves an idle member
	h.TimePasses(10 * time.Minute)
	hangsUp(t, h, ada, grace)
	expectXP(t, h, ada, 40)
	expectXP(t, h, grace, 40)
}

func TestMovingBetweenChannelsChecksBoth(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	joins(t, h, garden, linus)
	h.TimePasses(10 * time.Minute)
	joins(t, h, garden, grace) // leaves ada alone, and joins linus
	h.TimePasses(5 * time.Minute)
	hangsUp(t, h, ada, grace, linus)
	expectXP(t, h, ada, 100)
	expectXP(t, h, grace, 150)
	expectXP(t, h, linus, 50)
}

func TestAFullChannelGoesOnWhileCompanyRemains(t *testing.T) {
	h := voiceLevels(t)
	crowd := []puffsy.ID{ada, grace, linus}
	for n := range 20 {
		id := puffsy.ID(7000 + n)
		h.AddMember(id)
		crowd = append(crowd, id)
	}
	joins(t, h, booth, crowd...)
	h.TimePasses(5 * time.Minute)
	hangsUp(t, h, crowd[2:]...)
	h.TimePasses(5 * time.Minute)
	hangsUp(t, h, ada)
	for id, want := range map[puffsy.ID]int64{ada: 100, grace: 100, linus: 50, 7000: 50, 7019: 50} {
		expectXP(t, h, id, want)
	}
}

func TestVoiceHasNoCooldown(t *testing.T) {
	h := voiceLevels(t)
	set(t, h, "cooldown", 3600)
	joins(t, h, booth, ada, grace)
	for range 3 {
		h.TimePasses(time.Minute)
		hangsUp(t, h, grace)
		joins(t, h, booth, grace)
	}
	expectXP(t, h, ada, 30)
}

// talks lets this much time pass, with a correction every hour.
func talks(t *testing.T, h *sdktest.Host, d time.Duration) {
	t.Helper()
	for ; d > time.Hour; d -= time.Hour {
		h.TimePasses(time.Hour)
		corrects(t, h)
	}
	h.TimePasses(d)
}

// together puts ada and grace in voice for this long.
func together(t *testing.T, h *sdktest.Host, d time.Duration) {
	t.Helper()
	joins(t, h, booth, ada, grace)
	talks(t, h, d)
	hangsUp(t, h, ada, grace)
}

func TestVoiceEarnsForSoManyMinutesADay(t *testing.T) {
	h := voiceLevels(t)
	together(t, h, 100*time.Minute)
	expectXP(t, h, ada, 1000)
	together(t, h, 50*time.Minute)
	expectXP(t, h, ada, 1200) // 120 minutes
	together(t, h, 50*time.Minute)
	expectXP(t, h, ada, 1200)

	untilTheClockSays(h, 0) // the next day
	together(t, h, 30*time.Minute)
	expectXP(t, h, ada, 1500)
}

func TestAStretchOverMidnightCountsTowardBothDays(t *testing.T) {
	h := voiceLevels(t)
	untilTheClockSays(h, 21)
	together(t, h, 110*time.Minute) // until 22:50
	expectXP(t, h, ada, 1100)
	untilTheClockSays(h, 23)
	together(t, h, 80*time.Minute) // 10 left before midnight, and 20 after
	expectXP(t, h, ada, 1400)
	together(t, h, 110*time.Minute) // 100 left that day
	expectXP(t, h, ada, 2400)
}

func TestVoiceSettings(t *testing.T) {
	h := voiceLevels(t)
	set(t, h, "voice", 500)       // counts as 100
	set(t, h, "voice-minutes", 5) // a day
	together(t, h, 10*time.Minute)
	expectXP(t, h, ada, 500)
	set(t, h, "voice-minutes", 2) // less than today's already
	together(t, h, 10*time.Minute)
	expectXP(t, h, ada, 500)
	set(t, h, "voice-minutes", 6)
	set(t, h, "rate", 200)
	together(t, h, 10*time.Minute)
	expectXP(t, h, ada, 700)
	set(t, h, "voice-minutes", 9999) // counts as 1440
	set(t, h, "voice", 0)
	together(t, h, 10*time.Minute)
	expectXP(t, h, ada, 700)
}

func TestTimeInVoiceWhileXPIsPausedUsesUpNoMinutes(t *testing.T) {
	h := voiceLevels(t)
	set(t, h, "rate", 0)
	together(t, h, 120*time.Minute)
	set(t, h, "rate", 100)
	together(t, h, 10*time.Minute)
	expectXP(t, h, ada, 100)
}

func TestALevelReachedInVoiceIsAnnouncedInItsChat(t *testing.T) {
	h := voiceLevels(t)
	if err := h.SetString("message", "{name} is level {level}"); err != nil {
		t.Fatal(err)
	}
	joins(t, h, booth, ada, grace)
	h.TimePasses(10 * time.Minute)
	r := joins(t, h, garden, grace)
	if len(r.Messages) != 2 {
		t.Fatalf("got %+v, want both levels announced", r.Messages)
	}
	for _, m := range r.Messages {
		if m.ChannelID != booth || m.Content != "Grace is level 1" && m.Content != "Ada is level 1" {
			t.Errorf("got %+v, want it in the booth, where they earned it", m)
		}
	}
}

func TestVoiceMinutesStandWhenTheAnnouncementFails(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	h.TimePasses(10 * time.Minute)
	h.ForceBusy(2)
	if r := hangsUp(t, h, grace); len(r.Messages) != 0 || len(r.Logs) != 2 {
		t.Errorf("got %+v, want nothing sent and two lines logged", r)
	}
	hangsUp(t, h, ada, grace)
	expectXP(t, h, ada, 100)
	expectXP(t, h, grace, 100)
}

func TestLeavingTheServerFromVoiceKeepsYouOffTheLeaderboard(t *testing.T) {
	h := voiceLevels(t)
	hasXP(t, h, grace, 500)
	joins(t, h, booth, ada, grace)
	h.TimePasses(3 * time.Minute)
	h.RemoveMember(grace)
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: grace})) // before the change in voice
	hangsUp(t, h, grace)
	if got := board(t, h, ada); strings.Contains(got, "<@43>") {
		t.Errorf("leaderboard still has grace: %q", got)
	}
	h.AddMember(grace)
	expectXP(t, h, grace, 530)
}

// corrects runs the hourly correction.
func corrects(t *testing.T, h *sdktest.Host) {
	t.Helper()
	ok(t, h.Fire("voice", h.Now()))
	h.TimePasses(0) // whatever it left for a moment later
}

func TestTheCorrectionFindsWhoWasAlreadyInVoice(t *testing.T) {
	h := voiceLevels(t)
	h.SetVoice(in(booth, ada, grace)...) // before levels was installed
	corrects(t, h)
	h.TimePasses(5 * time.Minute)
	hangsUp(t, h, ada, grace)
	expectXP(t, h, ada, 50)
	expectXP(t, h, grace, 50)
}

func TestSomeoneWhoLeftUnnoticedEarnsNothingForIt(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace, linus)
	h.TimePasses(40 * time.Minute)
	h.SetVoice(in(booth, ada, linus)...) // grace left, and puffsy missed it
	corrects(t, h)
	hangsUp(t, h, grace)
	expectXP(t, h, grace, 0)
	h.TimePasses(10 * time.Minute)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 500) // never without company

	h.SetVoice() // linus too
	corrects(t, h)
	joins(t, h, booth, ada)
	h.TimePasses(10 * time.Minute)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 500) // linus is no company any more
}

func TestACorrectionWithNothingToCorrectCostsNoTime(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	for range 5 { // longer than a stretch is believed without one
		h.TimePasses(time.Hour)
		corrects(t, h)
	}
	set(t, h, "voice-minutes", 1440)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 3000)
}

func TestNotKnowingWhosInVoiceIsntAnEmptyServer(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	h.TimePasses(30 * time.Minute)
	h.WithoutVoice()
	corrects(t, h)
	h.TimePasses(30 * time.Minute)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 600)
	expectXP(t, h, grace, 600)
}

func TestTheAFKChannelIsRememberedWhilePuffsyCantTell(t *testing.T) {
	h := voiceLevels(t)
	h.SetAFKChannel(asleep)
	corrects(t, h)
	h.WithoutVoice()
	joins(t, h, asleep, ada, grace)
	h.TimePasses(10 * time.Minute)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 0)
}

func TestTimeWhilePausedForDaysEarnsNothing(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	corrects(t, h)
	h.TimePasses(72 * time.Hour)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 0)
}

func TestTheCorrectionCopesWithAVeryBusyServer(t *testing.T) {
	h := voiceLevels(t)
	var crowd []puffsy.ID
	for n := range 1300 {
		crowd = append(crowd, puffsy.ID(10000+n))
	}
	h.AddMember(crowd[0])
	h.AddMember(crowd[1299])
	h.SetVoice(in(booth, crowd...)...)
	ok(t, h.Fire("voice", h.Now()))
	if steps := h.TimePasses(0); len(steps) == 0 {
		t.Error("one run did it all, want it done in steps: a run may make only so many host calls")
	}
	h.TimePasses(5 * time.Minute)
	hangsUp(t, h, crowd[0], crowd[1299])
	expectXP(t, h, crowd[0], 50)
	expectXP(t, h, crowd[1299], 50)

	h.SetVoice(in(booth, crowd[0], ada)...) // everyone else left unnoticed
	corrects(t, h)
	hangsUp(t, h, crowd[0])
	h.TimePasses(5 * time.Minute)
	hangsUp(t, h, ada)
	expectXP(t, h, ada, 0) // nobody is left to be company
}

func TestTheRankCardShowsVoiceMinutesToday(t *testing.T) {
	h := voiceLevels(t)
	hasXP(t, h, ada, 100)
	shows := func(want string) {
		t.Helper()
		if got := field(card(t, h, ada), "Voice today"); got != want {
			t.Errorf("voice today is %q, want %q", got, want)
		}
	}
	shows("0 of 120 minutes")
	together(t, h, 45*time.Minute)
	shows("45 of 120 minutes")
	joins(t, h, booth, ada, grace)
	h.TimePasses(10*time.Minute + 30*time.Second)
	shows("55 of 120 minutes") // with those still running
	talks(t, h, 2*time.Hour)
	shows("120 of 120 minutes")
	set(t, h, "voice-minutes", 100)
	shows("100 of 100 minutes")
	hangsUp(t, h, ada, grace)

	untilTheClockSays(h, 0) // the next day
	shows("0 of 100 minutes")
	untilTheClockSays(h, 23)
	joins(t, h, booth, ada, grace)
	h.TimePasses(70 * time.Minute)
	shows("10 of 100 minutes") // only those since midnight

	for _, off := range []string{"voice", "voice-minutes", "rate"} { // voice earns nothing
		before := map[string]int64{"voice": 10, "voice-minutes": 100, "rate": 100}[off]
		set(t, h, off, 0)
		shows("")
		set(t, h, off, before)
	}
}

// The correction can run while a departure is still waiting in the Install's
// queue. It knows of it already, and the Event comes right after it.
func TestADepartureStillWaitingAtTheCorrectionEarnsItsXP(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	h.TimePasses(40 * time.Minute)
	h.SetVoice(in(booth, ada)...)
	ok(t, h.Fire("voice", h.Now()))
	hangsUp(t, h, grace)
	h.TimePasses(0) // what the correction left for after it
	expectXP(t, h, grace, 400)
	expectXP(t, h, ada, 400) // left alone by it
	hangsUp(t, h, grace, ada)
	expectXP(t, h, grace, 400)
	expectXP(t, h, ada, 400)
}

// The same, but the Event never comes, and the Firing comes twice.
func TestADepartureThatNeverComesEarnsNothingAndHoldsNobodyUp(t *testing.T) {
	h := voiceLevels(t)
	joins(t, h, booth, ada, grace)
	h.TimePasses(40 * time.Minute)
	h.SetVoice(in(booth, ada)...)
	ok(t, h.Fire("voice", h.Now()))
	corrects(t, h)
	hangsUp(t, h, grace) // much too late
	joins(t, h, booth, grace)
	h.TimePasses(10 * time.Minute)
	hangsUp(t, h, grace)
	expectXP(t, h, grace, 100)
	expectXP(t, h, ada, 100)
}
