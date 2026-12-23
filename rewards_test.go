package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
	"github.com/trevorphillipscoding/puffsy-sdk/sdktest"
)

// Roles a Server Admin may make rewards, and one that never is.
const (
	bronze puffsy.ID = 301
	silver puffsy.ID = 302
	gold   puffsy.ID = 303
	helper puffsy.ID = 399
)

// submitReward submits the Reward roles Page's form.
func submitReward(h *sdktest.Host, level int64, role puffsy.ID) sdktest.SubmitResult {
	h.AddRole(role)
	return h.SubmitPage("rewards", "add", map[string]any{"level": level, "role": role})
}

// rewarding is levels with these rewards, added on the Page.
func rewarding(t *testing.T, rewards map[int64]puffsy.ID) *sdktest.Host {
	t.Helper()
	h := levels(t)
	for level, role := range rewards {
		if r := submitReward(h, level, role); r.Err != nil || r.Done == nil {
			t.Fatalf("adding level %d: got %+v", level, r)
		}
	}
	return h
}

// pressRemove presses Remove beside a reward on the Page.
func pressRemove(t *testing.T, h *sdktest.Host, role puffsy.ID) {
	t.Helper()
	r := h.SubmitPage("rewards", "remove", nil, sdktest.WithButtonParams(map[string]string{"role": role.String()}))
	if r.Err != nil || r.Done == nil {
		t.Fatalf("removing role %d: got %+v", role, r)
	}
}

// table is the Reward roles Page's table with this first column, or nil.
func table(t *testing.T, h *sdktest.Host, column string) *puffsy.TableBlock {
	t.Helper()
	p := h.OpenPage("rewards")
	if p.Err != nil {
		t.Fatalf("opening Reward roles: %v", p.Err)
	}
	for _, b := range p.Blocks {
		if b.Table != nil && b.Table.Columns[0] == column {
			return b.Table
		}
	}
	return nil
}

func TestTheRewardRolesPageListsAddsAndRemoves(t *testing.T) {
	h := levels(t)
	if table(t, h, "Level") != nil {
		t.Fatal("there's a list before there are rewards")
	}
	for _, r := range []struct {
		level int64
		role  puffsy.ID
	}{{20, gold}, {5, bronze}, {10, silver}} {
		if got := submitReward(h, r.level, r.role); got.Err != nil || got.Done == nil {
			t.Fatalf("adding level %d: got %+v", r.level, got)
		}
	}
	pressRemove(t, h, silver)

	list := table(t, h, "Level")
	if list == nil || len(list.Rows) != 2 {
		t.Fatalf("got %+v, want two rewards", list)
	}
	for n, want := range []struct {
		level int64
		role  puffsy.ID
	}{{5, bronze}, {20, gold}} {
		cells := list.Rows[n].Cells
		if cells[0].Number != want.level || cells[1].Kind != puffsy.CellRole || cells[1].ID != want.role || !cells[2].Button.Destructive {
			t.Errorf("row %d is %+v, want level %d giving %d with a destructive button", n, cells, want.level, want.role)
		}
	}
}

func TestRewardsThatCantBeAdded(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	for _, c := range []struct {
		level   int64
		role    puffsy.ID
		field   string
		problem string
	}{
		{0, silver, "level", "Pick a level from 1 to 1,000."},
		{1001, silver, "level", "Pick a level from 1 to 1,000."},
		{5, silver, "level", "Level 5 has a reward already. Remove that one first."},
		{6, bronze, "role", "That role is the reward for level 5 already."},
		{6, sdktest.DefaultServerID, "role", "Everyone has @everyone already. Pick another role."},
	} {
		r := submitReward(h, c.level, c.role)
		if len(r.Problems) != 1 || r.Problems[0].Field != c.field || r.Problems[0].Message != c.problem {
			t.Errorf("level %d giving %d: got %+v, want %q", c.level, c.role, r, c.problem)
		}
	}
	if list := table(t, h, "Level"); len(list.Rows) != 1 {
		t.Errorf("the list is %+v, want only the first reward", list.Rows)
	}
}

func TestThereAreAtMost25Rewards(t *testing.T) {
	h := levels(t)
	for n := range int64(25) {
		if r := submitReward(h, n+1, puffsy.ID(500+n)); r.Done == nil {
			t.Fatalf("reward %d: got %+v", n+1, r)
		}
	}
	if r := submitReward(h, 26, gold); len(r.Problems) != 1 || !strings.Contains(r.Problems[0].Message, "25") {
		t.Errorf("a 26th reward: got %+v, want it refused", r)
	}
	pressRemove(t, h, 500)
	if r := submitReward(h, 26, gold); r.Done == nil {
		t.Errorf("after removing one: got %+v, want it added", r)
	}
}

// changes are the role changes a run made, as in "+301".
func changes(r sdktest.Result) []string {
	var got []string
	for _, c := range r.RoleChanges {
		sign := "-"
		if c.Added {
			sign = "+"
		}
		got = append(got, sign+c.RoleID.String())
	}
	slices.Sort(got)
	return got
}

func expectChanges(t *testing.T, what string, r sdktest.Result, want ...string) {
	t.Helper()
	if got := changes(r); !slices.Equal(got, want) {
		t.Errorf("%s: role changes %v, want %v", what, got, want)
	}
}

// XP that puts a member just short of levels 5 and 10, and between them.
const (
	nearly5  = 1149 // 100 + 155 + 220 + 295 + 380 is 1,150
	nearly10 = 4674
	level7   = 2100
)

func TestReachingARewardSwapsRoles(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze, 10: silver})
	h.SetMember(puffsy.ServerMember{ID: ada, Roles: []puffsy.ID{helper}})

	hasXP(t, h, ada, nearly5)
	expectChanges(t, "reaching level 5", chats(t, h, ada), "+301")
	h.TimePasses(time.Minute)
	expectChanges(t, "earning more", chats(t, h, ada))
	hasXP(t, h, ada, nearly10)
	expectChanges(t, "reaching level 10", chats(t, h, ada), "+302", "-301")
	hasXP(t, h, ada, level7)
	expectChanges(t, "back at level 7", chats(t, h, ada), "+301", "-302")
	hasXP(t, h, ada, 100)
	expectChanges(t, "back at level 1", chats(t, h, ada), "-301")
}

func TestPassingSeveralRewardsGivesOnlyTheHighest(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{1: bronze, 2: silver, 3: gold})
	hasXP(t, h, ada, 90)
	set(t, h, "rate", 1000)
	set(t, h, "reaction-received", 100)
	expectChanges(t, "from level 0 to 4", reacts(t, h, grace, ada), "+303")
}

func TestRolesFollowChangedRewardsAtTheNextXP(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	hasXP(t, h, ada, level7)
	expectChanges(t, "with a reward at 5", chats(t, h, ada), "+301")

	submitReward(h, 6, silver)
	h.TimePasses(time.Minute)
	expectChanges(t, "with another at 6", chats(t, h, ada), "+302", "-301")

	// silver stops being a reward, so ada keeps it from now on.
	pressRemove(t, h, silver)
	h.TimePasses(time.Minute)
	expectChanges(t, "with the one at 6 removed", chats(t, h, ada), "+301")
	pressRemove(t, h, bronze)
	h.TimePasses(time.Minute)
	expectChanges(t, "with none left", chats(t, h, ada))
	hasXP(t, h, ada, 5)
	expectChanges(t, "back at level 0", chats(t, h, ada))
}

func TestARoleTakenByHandStaysOffUntilTheNextReward(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze, 10: silver})
	hasXP(t, h, ada, level7)
	expectChanges(t, "reaching a reward", chats(t, h, ada), "+301")
	h.SetMember(puffsy.ServerMember{ID: ada})
	h.TimePasses(time.Minute)
	expectChanges(t, "after a moderator took it", chats(t, h, ada))
	hasXP(t, h, ada, nearly10)
	expectChanges(t, "reaching the next", chats(t, h, ada), "+302")
}

func TestReturningMembersGetTheirRoleBack(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	hasXP(t, h, ada, level7)
	chats(t, h, ada)

	for _, sawThemLeave := range []bool{true, false} {
		h.RemoveMember(ada)
		if sawThemLeave {
			ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: ada, Username: "ada"}))
		}
		h.AddMember(ada)
		r := ok(t, h.DeliverMemberJoin(puffsy.MemberJoin{MemberID: ada, Username: "ada"}))
		expectChanges(t, "coming back", r, "+301")
		if len(r.Messages) != 0 {
			t.Errorf("coming back announced %+v", r.Messages)
		}
	}

	// A return that's missed is made up for at the next XP.
	h.RemoveMember(ada)
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: ada, Username: "ada"}))
	h.AddMember(ada)
	h.TimePasses(time.Minute)
	expectChanges(t, "chatting after a missed return", chats(t, h, ada), "+301")

	h.AddMember(7)
	expectChanges(t, "someone new", ok(t, h.DeliverMemberJoin(puffsy.MemberJoin{MemberID: 7, Username: "new"})))
}

func TestTheAnnouncementNamesTheRewardGiven(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{1: bronze, 2: silver})
	// ada goes from 95 XP to 105, which is level 1.
	if got, want := announces(t, h, "{member} is level {level}!"), "<@42> is level 1! They earned <@&301>."; got != want {
		t.Errorf("without {role} got %q, want %q", got, want)
	}
	h.SetMember(puffsy.ServerMember{ID: ada})
	if got, want := announces(t, h, "{role} for {member}"), "<@&301> for <@42>"; got != want {
		t.Errorf("with {role} got %q, want %q", got, want)
	}

	// Level 3 has no reward of its own.
	if err := h.SetString("message", "Level {level} [{role}]"); err != nil {
		t.Fatal(err)
	}
	hasXP(t, h, ada, 474)
	chats(t, h, ada) // gives silver, on reaching level 3
	h.TimePasses(time.Minute)
	hasXP(t, h, ada, 769)
	if r := chats(t, h, ada); len(r.Messages) != 1 || r.Messages[0].Content != "Level 4 []" {
		t.Errorf("without a new reward got %+v", r.Messages)
	}
}

func TestTheRankCardShowsTheNextReward(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze, 1000: silver})
	hasXP(t, h, ada, 100)
	if got := field(card(t, h, ada), "Next reward"); got != "<@&301> at level 5" {
		t.Errorf("next reward is %q, want bronze's", got)
	}
	hasXP(t, h, ada, 1150)
	if got := field(card(t, h, ada), "Next reward"); got != "<@&302> at level 1,000" {
		t.Errorf("on reaching level 5 the next reward is %q, want silver's", got)
	}
	pressRemove(t, h, silver)
	for _, f := range card(t, h, ada).Fields {
		if f.Name == "Next reward" {
			t.Errorf("with every reward reached the card shows %+v", f)
		}
	}
}

// problems are the lines of the Page's table of what lately went wrong, as
// in "give 301: why".
func problems(t *testing.T, h *sdktest.Host) []string {
	t.Helper()
	list := table(t, h, "Role")
	if list == nil {
		return nil
	}
	var lines []string
	for _, r := range list.Rows {
		lines = append(lines, r.Cells[1].Text+" "+r.Cells[0].ID.String()+": "+r.Cells[2].Text)
	}
	return lines
}

func expectProblem(t *testing.T, h *sdktest.Host, start, why string) {
	t.Helper()
	got := problems(t, h)
	if len(got) != 1 || !strings.HasPrefix(got[0], start) || !strings.Contains(got[0], why) {
		t.Errorf("the Page's problems are %q, want one starting %q that says %q", got, start, why)
	}
}

func TestARoleThatCantBeGivenShowsOnThePageAndXPStands(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	if got := problems(t, h); got != nil {
		t.Errorf("before anything went wrong the Page shows %q", got)
	}
	h.LackPermission(puffsy.ManageRoles)
	hasXP(t, h, ada, nearly5)
	r := chats(t, h, ada)
	expectChanges(t, "without the permission", r)
	if len(r.Messages) != 1 || r.Messages[0].Content != "🎉 <@42> reached **level 5**!" {
		t.Errorf("got %+v, want the level announced without a role", r.Messages)
	}
	if xpOf(t, h, ada) <= nearly5 {
		t.Error("the message earned no XP")
	}
	expectProblem(t, h, "Give 301:", "Manage Roles")

	h.GrantPermission(puffsy.ManageRoles)
	h.TimePasses(time.Minute)
	expectChanges(t, "once it's granted", chats(t, h, ada), "+301")
	if got := problems(t, h); got != nil {
		t.Errorf("once the role was given the Page still shows %q", got)
	}
}

func TestARoleThatCantBeTakenShowsOnThePage(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze, 10: silver})
	h.SetMember(puffsy.ServerMember{ID: ada, Roles: []puffsy.ID{silver, bronze}})
	h.LackPermission(puffsy.ManageRoles)
	hasXP(t, h, ada, level7)
	expectChanges(t, "without the permission", chats(t, h, ada))
	expectProblem(t, h, "Take 302:", "Manage Roles")
}

func TestAMemberKeepsTheirRewardWhenTheNextCantBeGiven(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze, 10: silver})
	h.SetMember(puffsy.ServerMember{ID: ada, Roles: []puffsy.ID{bronze}})
	h.LackPermission(puffsy.ManageRoles)
	hasXP(t, h, ada, nearly10)
	chats(t, h, ada)
	expectProblem(t, h, "Give 302:", "Manage Roles") // and none about taking bronze
}

func TestRewardsPastTheBudgetComeLater(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{1: bronze})
	for n := range 300 {
		h.AddMember(puffsy.ID(5000 + n))
		hasXP(t, h, puffsy.ID(5000+n), 200)
		expectChanges(t, "within the Budget", chats(t, h, puffsy.ID(5000+n)), "+301")
	}
	hasXP(t, h, ada, 200)
	expectChanges(t, "past it", chats(t, h, ada))
	expectProblem(t, h, "Give 301:", "300 role changes")
	h.TimePasses(time.Hour)
	expectChanges(t, "an hour later", chats(t, h, ada), "+301")
}

func TestAMemberWhoCantBeLookedUpGetsTheirRoleLater(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	hasXP(t, h, ada, level7)
	h.ForceBusy(1)
	expectChanges(t, "while Discord is busy", chats(t, h, ada))
	expectProblem(t, h, "Give 301:", "busy")
	h.TimePasses(time.Minute)
	expectChanges(t, "a minute later", chats(t, h, ada), "+301")
}

func TestARefusedRoleIsntTriedAgainAtOnce(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	hasXP(t, h, ada, level7)
	// As when a role was deleted in Discord, which sdktest can't pretend.
	doc := puffsy.NewDocument(bronze.String())
	doc.SetInt("role", int64(bronze))
	doc.SetBool("giving", true)
	doc.SetString("code", puffsy.CodeInvalidRequest)
	doc.SetInt("at", h.Now().UnixMilli())
	if err := h.Collection("reward-problems").Put(doc); err != nil {
		t.Fatal(err)
	}
	expectProblem(t, h, "Give 301:", "deleted")
	expectChanges(t, "right after Discord refused", chats(t, h, ada))
	h.TimePasses(10 * time.Minute)
	expectChanges(t, "10 minutes later", chats(t, h, ada), "+301")
}

func TestOldProblemsAndRemovedRewardsProblemsAreGone(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{5: bronze})
	h.LackPermission(puffsy.ManageRoles)
	hasXP(t, h, ada, level7)
	chats(t, h, ada)
	expectProblem(t, h, "Give 301:", "Manage Roles")
	h.TimePasses(8 * 24 * time.Hour)
	if got := problems(t, h); got != nil {
		t.Errorf("8 days later the Page shows %q", got)
	}
	chats(t, h, ada)
	expectProblem(t, h, "Give 301:", "Manage Roles")
	pressRemove(t, h, bronze)
	if got := problems(t, h); got != nil {
		t.Errorf("with the reward removed the Page shows %q", got)
	}
}

func TestARewardReachedInVoice(t *testing.T) {
	h := rewarding(t, map[int64]puffsy.ID{1: bronze})
	untilTheClockSays(h, 12)
	h.AddChannel(booth)
	hasXP(t, h, ada, 90)
	hasXP(t, h, grace, 90)
	joins(t, h, booth, ada, grace)
	h.TimePasses(3 * time.Minute)

	// grace leaves the Server from voice, and puffsy hears of that first.
	h.RemoveMember(grace)
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: grace}))
	r := hangsUp(t, h, grace)
	if len(r.RoleChanges) != 1 || r.RoleChanges[0] != (sdktest.RoleChange{MemberID: ada, RoleID: bronze, Added: true}) {
		t.Errorf("got role changes %+v, want only ada's", r.RoleChanges)
	}
	if got := problems(t, h); got != nil {
		t.Errorf("the Page shows %q because grace left", got)
	}
	h.AddMember(grace)
	expectChanges(t, "grace coming back", ok(t, h.DeliverMemberJoin(puffsy.MemberJoin{MemberID: grace})), "+301")
}
