package main

import (
	"slices"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
	"github.com/trevorphillipscoding/puffsy-sdk/sdktest"
)

// leaderboardShown is what the Leaderboard Page shows.
type leaderboardShown struct {
	top   []standing
	chart *puffsy.ChartBlock
	text  []string // its paragraphs
}

// standing is a member's row in the Page's table.
type standing struct {
	member    puffsy.ID
	level, xp int64
}

func openLeaderboard(t *testing.T, h *sdktest.Host) leaderboardShown {
	t.Helper()
	r := h.OpenPage("leaderboard")
	if r.Err != nil {
		t.Fatalf("opening Leaderboard: %v", r.Err)
	}
	var p leaderboardShown
	for _, b := range r.Blocks {
		switch {
		case b.Table != nil:
			for _, row := range b.Table.Rows {
				p.top = append(p.top, standing{row.Cells[0].ID, row.Cells[1].Number, row.Cells[2].Number})
			}
		case b.Chart != nil:
			p.chart = b.Chart
		case b.Text != nil && b.Text.Level == 0:
			p.text = append(p.text, b.Text.Spans[0].Text)
		}
	}
	return p
}

func TestTheLeaderboardPageShowsTheTopMembers(t *testing.T) {
	h := levels(t)
	for n := range int64(11) {
		hasXP(t, h, puffsy.ID(500+n), 1_000+n)
	}
	hasXP(t, h, ada, 4_675)
	top := openLeaderboard(t, h).top
	if len(top) != 10 {
		t.Fatalf("got %d members, want 10", len(top))
	}
	if top[0] != (standing{ada, 10, 4_675}) || top[1] != (standing{510, 4, 1_010}) || top[9] != (standing{502, 4, 1_002}) {
		t.Errorf("got %+v, want ada and then the others by XP", top)
	}
}

func TestALeaderboardPageWithNobodyOnIt(t *testing.T) {
	p := openLeaderboard(t, levels(t))
	if p.top != nil || p.chart != nil || !slices.Equal(p.text, []string{"Nobody has earned any XP yet. Chat or react to get started."}) {
		t.Errorf("got %+v, want it to say nobody has XP", p)
	}
}

const oneDay = 24 * time.Hour

// expectDaily checks that the chart shows these totals, by how many days ago
// and then from chat, reactions and voice, and nothing on its other days.
func expectDaily(t *testing.T, h *sdktest.Host, want map[int][3]int64) {
	t.Helper()
	c := openLeaderboard(t, h).chart
	if c == nil || len(c.Times) != 30 || len(c.Series) != 3 {
		t.Fatalf("got %+v, want a chart of 30 days with 3 series", c)
	}
	for i, name := range []string{"Chat", "Reactions", "Voice"} {
		values := make([]int64, 30)
		for ago, xp := range want {
			values[29-ago] = xp[i]
		}
		if c.Series[i].Name != name || !slices.Equal(c.Series[i].Values, values) {
			t.Errorf("got %+v, want %s to be %v", c.Series[i], name, values)
		}
	}
}

func TestTheLeaderboardPageShowsXPADayFromEachActivity(t *testing.T) {
	h := voiceLevels(t)
	hasXP(t, h, grace, 1_000)
	reacts(t, h, ada, grace) // 30 days ago: too old to show
	h.TimePasses(oneDay)
	reacts(t, h, ada, grace)
	h.TimePasses(28 * oneDay)
	together(t, h, 7*time.Minute)
	h.TimePasses(oneDay)
	before := xpOf(t, h, ada)
	chats(t, h, ada)
	chats(t, h, ada) // on cooldown
	chatted := xpOf(t, h, ada) - before
	reacts(t, h, ada, grace)
	reacts(t, h, linus, ada)
	expectDaily(t, h, map[int][3]int64{29: {0, 13, 0}, 1: {0, 0, 140}, 0: {chatted, 26, 0}})

	// Each day is at noon UTC, so it reads as its own date almost anywhere.
	y, m, d := h.Now().UTC().Date()
	noon := time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
	for i, at := range openLeaderboard(t, h).chart.Times {
		if want := noon.AddDate(0, 0, i-29); !at.Equal(want) {
			t.Errorf("day %d is at %v, want %v", i, at, want)
		}
	}
}

func TestDailyXPIsWhatMembersGotAtTheXPRate(t *testing.T) {
	h := levels(t)
	hasXP(t, h, grace, 1_000)
	set(t, h, "rate", 200)
	reacts(t, h, ada, grace)
	expectDaily(t, h, map[int][3]int64{0: {0, 26, 0}})
}

func TestDaysAreInTheServerTimezone(t *testing.T) {
	h := levels(t)
	h.SetServerTimezone("Asia/Tokyo") // 9 hours ahead, all year
	hasXP(t, h, grace, 1_000)
	untilTheClockSays(h, 14)
	h.TimePasses(59 * time.Minute)
	reacts(t, h, ada, grace) // 23:59 there
	h.TimePasses(time.Minute)
	reacts(t, h, linus, grace)
	reacts(t, h, linus, grace) // on cooldown
	expectDaily(t, h, map[int][3]int64{1: {0, 13, 0}, 0: {0, 13, 0}})
}

func TestNoXPInTheLast30Days(t *testing.T) {
	h := levels(t)
	chats(t, h, ada)
	h.TimePasses(30 * oneDay)
	p := openLeaderboard(t, h)
	if len(p.top) != 1 || p.chart != nil || !slices.Equal(p.text, []string{"Nobody has earned any XP in the last 30 days."}) {
		t.Errorf("got %+v, want ada and no chart", p)
	}
}

// clearsUp runs the daily clear-up.
func clearsUp(t *testing.T, h *sdktest.Host) {
	t.Helper()
	ok(t, h.Fire("clear-up", h.Now()))
}

// The Page shows only 30 days, so what's kept past them can't be seen
// through it.
func TestDailyXPIsDroppedAfter90Days(t *testing.T) {
	h := levels(t)
	chats(t, h, ada)
	kept := func() int { return len(h.Collection("days").IDs()) }
	h.TimePasses(90 * oneDay)
	clearsUp(t, h)
	if kept() != 1 {
		t.Fatal("dropped on its 90th day")
	}
	h.TimePasses(oneDay)
	chats(t, h, ada)
	clearsUp(t, h)
	if kept() != 1 {
		t.Errorf("%d days kept, want only today", kept())
	}
	if xpOf(t, h, ada) < 30 {
		t.Error("ada lost XP with the daily numbers")
	}
}

// submitChange submits the Leaderboard Page's form.
func submitChange(h *sdktest.Host, member puffsy.ID, change string, amount int64) sdktest.SubmitResult {
	return h.SubmitPage("leaderboard", "change", map[string]any{"member": member, "change": change, "amount": amount})
}

func TestChangingAMembersXPOrLevel(t *testing.T) {
	for _, c := range []struct {
		change       string
		from, amount int64
		want         int64
		says         string
	}{
		{"Add XP", 0, 500, 500, "Saved. They now have 500 XP, level 3."},
		{"Add XP", 1_000, 234, 1_234, "Saved. They now have 1,234 XP, level 5."},
		{"Remove XP", 1_000, 1, 999, "Saved. They now have 999 XP, level 4."},
		{"Remove XP", 1_000, 5_000, 0, "Saved. They now have 0 XP, level 0."},
		{"Set XP", 1_000, 4_675, 4_675, "Saved. They now have 4,675 XP, level 10."},
		{"Set XP", 1_000, 0, 0, "Saved. They now have 0 XP, level 0."},
		// A level is as much XP as reaching it takes.
		{"Add levels", 0, 1, 100, "Saved. They now have 100 XP, level 1."},
		{"Add levels", 300, 8, 4_675, "Saved. They now have 4,675 XP, level 10."},
		{"Add levels", 300, 1_000, 1_689_242_500, "Saved. They now have 1,689,242,500 XP, level 1,000."},
		{"Remove levels", 5_000, 8, 255, "Saved. They now have 255 XP, level 2."},
		{"Remove levels", 5_000, 11, 0, "Saved. They now have 0 XP, level 0."},
		{"Set level", 5_000, 1, 100, "Saved. They now have 100 XP, level 1."},
		{"Set level", 5_000, 10, 4_675, "Saved. They now have 4,675 XP, level 10."},
	} {
		h := levels(t)
		if c.from > 0 {
			hasXP(t, h, ada, c.from)
		}
		r := submitChange(h, ada, c.change, c.amount)
		if r.Err != nil || r.Done == nil || r.Done.Message != c.says {
			t.Errorf("%s %d from %d: got %+v, want %q", c.change, c.amount, c.from, r, c.says)
		}
		expectXP(t, h, ada, c.want)
	}
}

func TestChangesThatCantBeMade(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 1_000)
	const tooMuch, tooMany = "Pick a number from 1 to 10,000,000,000.", "Pick a number from 1 to 1,000."
	for _, c := range []struct {
		member puffsy.ID
		change string
		amount int64
		field  string
		says   string
	}{
		{ada, "Add XP", 0, "amount", tooMuch},
		{ada, "Add XP", -5, "amount", tooMuch},
		{ada, "Add XP", 10_000_000_001, "amount", tooMuch},
		{ada, "Remove XP", 0, "amount", tooMuch},
		{ada, "Set XP", -1, "amount", "Pick a number from 0 to 10,000,000,000."},
		{ada, "Add levels", 0, "amount", tooMany},
		{ada, "Remove levels", 1_001, "amount", tooMany},
		{ada, "Set level", 1_001, "amount", "Pick a number from 0 to 1,000."},
		{ada, "Set XP", 1_000, "", "That changes nothing: they have 1,000 XP, level 4."},
		{grace, "Remove XP", 10, "", "That changes nothing: they have 0 XP, level 0."},
		{grace, "Remove levels", 1, "", "That changes nothing: they have 0 XP, level 0."},
		{robot, "Add XP", 10, "member", "Bots don't earn XP."},
	} {
		r := submitChange(h, c.member, c.change, c.amount)
		if r.Err != nil || len(r.Problems) != 1 || r.Problems[0].Field != c.field || r.Problems[0].Message != c.says {
			t.Errorf("%s %d: got %+v, want %q", c.change, c.amount, r, c.says)
		}
	}
	if r := submitChange(h, 999, "Add XP", 10); len(r.Problems) != 1 || r.Problems[0].Field != "member" {
		t.Errorf("someone not in the Server: got %+v, want a problem", r)
	}
	if top := openLeaderboard(t, h).top; !slices.Equal(top, []standing{{ada, 4, 1_000}}) {
		t.Errorf("got %+v, want ada as before", top)
	}
}

func TestAtTheTopAddingLevelsTakesNoXP(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 2_000_000_000)
	if r := submitChange(h, ada, "Add levels", 1); len(r.Problems) != 1 {
		t.Errorf("got %+v, want it to say that changes nothing", r)
	}
	expectXP(t, h, ada, 2_000_000_000)
}

func TestNoChangeWhileTheMemberCantBeLookedUp(t *testing.T) {
	h := levels(t)
	h.ForceBusy(1)
	r := submitChange(h, ada, "Add XP", 100)
	if len(r.Problems) != 1 || r.Problems[0].Message != "puffsy was too busy just then, so nothing changed. Try again." {
		t.Errorf("got %+v, want it to say to try again", r)
	}
	expectXP(t, h, ada, 0)
}

func TestAChangeAnnouncesNothingAndIsntDailyXP(t *testing.T) {
	h := levels(t)
	chats(t, h, grace)
	earned := xpOf(t, h, grace)
	r := submitChange(h, ada, "Set level", 20)
	if r.Done == nil || len(r.Messages) != 0 {
		t.Errorf("got %+v, want it done and nothing announced", r)
	}
	if r := chats(t, h, ada); len(r.Messages) != 0 { // still level 20
		t.Errorf("got %+v, want the level never announced", r.Messages)
	}
	ada20 := xpOf(t, h, ada) - 23_850
	expectDaily(t, h, map[int][3]int64{0: {earned + ada20, 0, 0}})
}

func TestRewardRolesFollowAChange(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze, 10: silver})
	expectChanges(t, "up to level 5", submitChange(h, ada, "Set level", 5).Result, "+301")
	h.SetMember(puffsy.ServerMember{ID: ada, Roles: []puffsy.ID{bronze}})
	expectChanges(t, "up to level 10", submitChange(h, ada, "Add levels", 5).Result, "+302", "-301")
	h.SetMember(puffsy.ServerMember{ID: ada, Roles: []puffsy.ID{silver}})
	expectChanges(t, "down to no XP", submitChange(h, ada, "Set XP", 0).Result, "-302")
}

func TestAChangePutsSomeoneWhoseReturnWasMissedBack(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 1_000)
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: ada}))
	if r := submitChange(h, ada, "Add XP", 5); r.Done == nil {
		t.Fatalf("got %+v, want it done", r)
	}
	if top := openLeaderboard(t, h).top; !slices.Equal(top, []standing{{ada, 4, 1_005}}) {
		t.Errorf("got %+v, want ada back", top)
	}
}
