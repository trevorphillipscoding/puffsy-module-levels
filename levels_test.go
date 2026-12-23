package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
	"github.com/trevorphillipscoding/puffsy-sdk/sdktest"
)

const (
	lounge puffsy.ID = 66 // where members talk
	news   puffsy.ID = 77 // where a Server Admin may have level-ups announced
	ada    puffsy.ID = 42
	grace  puffsy.ID = 43
	robot  puffsy.ID = 44
)

// levels is the Module in a Server with ada, grace and a bot, every Setting
// at its default.
func levels(t *testing.T) *sdktest.Host {
	t.Helper()
	h := sdktest.New(t, Module)
	h.AddChannel(lounge)
	h.AddChannel(news)
	h.SetMember(puffsy.ServerMember{ID: ada, Username: "ada", DisplayName: "Ada", AvatarURL: "https://cdn.example.com/ada.png"})
	h.SetMember(puffsy.ServerMember{ID: grace, Username: "grace", DisplayName: "Grace"})
	h.SetMember(puffsy.ServerMember{ID: robot, Username: "robot", Bot: true})
	return h
}

// set sets a whole-number Setting.
func set(t *testing.T, h *sdktest.Host, name string, v int64) {
	t.Helper()
	if err := h.SetInteger(name, v); err != nil {
		t.Fatal(err)
	}
}

func ok(t *testing.T, r sdktest.Result) sdktest.Result {
	t.Helper()
	if r.Err != nil {
		t.Fatalf("the Module failed: %v", r.Err)
	}
	return r
}

var lastMessage puffsy.ID = 1000

// chats delivers a new message of member's in the lounge.
func chats(t *testing.T, h *sdktest.Host, member puffsy.ID) sdktest.Result {
	t.Helper()
	lastMessage++
	return ok(t, h.DeliverMessageSend(puffsy.MessageSend{
		ChannelID: lounge, MessageID: lastMessage, AuthorID: member, Username: "user" + member.String(), SentAt: h.Now(),
	}))
}

// reacts delivers member's reaction to a message of author's in the lounge.
func reacts(t *testing.T, h *sdktest.Host, member, author puffsy.ID) sdktest.Result {
	t.Helper()
	return ok(t, h.DeliverReactionAdd(puffsy.ReactionAdd{
		ChannelID: lounge, MessageID: 900, MemberID: member, Username: "user" + member.String(), Emoji: "🎉", MessageAuthorID: author,
	}))
}

// hasXP puts a member on the leaderboard with this much XP, for totals that
// would take too many Events to earn.
func hasXP(t *testing.T, h *sdktest.Host, member puffsy.ID, xp int64) {
	t.Helper()
	doc := puffsy.NewDocument(member.String())
	doc.SetMember("member", member)
	setXP(doc, xp)
	if err := h.Collection("members").Put(doc); err != nil {
		t.Fatal(err)
	}
}

// card is the embed /levels rank answers about member, everyone can see it.
func card(t *testing.T, h *sdktest.Host, member puffsy.ID) puffsy.Embed {
	t.Helper()
	r := ok(t, h.Run("rank", sdktest.User("member", member)))
	if !r.Replied || r.Reply.Ephemeral || len(r.Reply.Embeds()) != 1 {
		t.Fatalf("rank of %d: got %+v, want one public embed", member, r)
	}
	return r.Reply.Embeds()[0]
}

func field(e puffsy.Embed, name string) string {
	for _, f := range e.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// xpOf is the XP on member's rank card, or 0 when it says they have none.
func xpOf(t *testing.T, h *sdktest.Host, member puffsy.ID) int64 {
	t.Helper()
	e := card(t, h, member)
	text := field(e, "XP")
	if text == "" && strings.Contains(e.Description, "hasn't earned any XP yet") {
		return 0
	}
	xp, err := strconv.ParseInt(strings.ReplaceAll(text, ",", ""), 10, 64)
	if err != nil {
		t.Fatalf("rank card's XP is %q: %v", text, err)
	}
	return xp
}

func expectXP(t *testing.T, h *sdktest.Host, member puffsy.ID, want int64) {
	t.Helper()
	if got := xpOf(t, h, member); got != want {
		t.Errorf("%d has %d XP, want %d", member, got, want)
	}
}

// board is the text of the leaderboard as member runs it.
func board(t *testing.T, h *sdktest.Host, member puffsy.ID) string {
	t.Helper()
	r := ok(t, h.Run("leaderboard", sdktest.AsMember(member, "someone")))
	if !r.Replied || r.Reply.Ephemeral || len(r.Reply.Embeds()) != 1 {
		t.Fatalf("leaderboard: got %+v, want one public embed", r)
	}
	return r.Reply.Embeds()[0].Description
}

func TestAMessageEarns15To25XPOncePerCooldown(t *testing.T) {
	h := levels(t)
	seen := map[int64]bool{}
	var before int64
	for range 300 {
		chats(t, h, ada)
		chats(t, h, ada) // too soon
		h.TimePasses(59 * time.Second)
		chats(t, h, ada) // still too soon
		xp := xpOf(t, h, ada)
		seen[xp-before] = true
		before = xp
		h.TimePasses(time.Second)
	}
	for got := range seen {
		if got < 15 || got > 25 {
			t.Errorf("a message earned %d XP, want 15 to 25", got)
		}
	}
	if len(seen) != 11 {
		t.Errorf("300 messages earned %d different amounts, want all 11 from 15 to 25", len(seen))
	}
}

func TestEachMemberHasTheirOwnCooldown(t *testing.T) {
	h := levels(t)
	chats(t, h, ada)
	chats(t, h, grace)
	if xpOf(t, h, grace) == 0 {
		t.Error("grace earned nothing, held back by ada's cooldown")
	}
}

func TestTheCooldownIsASetting(t *testing.T) {
	h := levels(t)
	set(t, h, "cooldown", 0)
	for range 3 {
		chats(t, h, ada)
	}
	if xp := xpOf(t, h, ada); xp < 45 {
		t.Errorf("3 messages without a cooldown earned %d XP, want at least 45", xp)
	}
	set(t, h, "cooldown", 99999) // counts as 3600
	h.TimePasses(3599 * time.Second)
	before := xpOf(t, h, ada)
	chats(t, h, ada)
	expectXP(t, h, ada, before)
	h.TimePasses(time.Second)
	chats(t, h, ada)
	if xpOf(t, h, ada) == before {
		t.Error("nothing earned an hour later, want the cooldown held to 3600")
	}
}

func TestAMessageDeliveredTwiceCountsOnce(t *testing.T) {
	h := levels(t)
	set(t, h, "cooldown", 0)
	m := puffsy.MessageSend{ChannelID: lounge, MessageID: 5, AuthorID: ada, Username: "ada"}
	ok(t, h.DeliverMessageSend(m))
	before := xpOf(t, h, ada)
	ok(t, h.DeliverMessageSend(m))
	expectXP(t, h, ada, before)
}

func TestBotsAndWebhooksEarnNothing(t *testing.T) {
	h := levels(t)
	ok(t, h.DeliverMessageSend(puffsy.MessageSend{ChannelID: lounge, MessageID: 5, AuthorID: robot, Bot: true}))
	ok(t, h.DeliverMessageSend(puffsy.MessageSend{ChannelID: lounge, MessageID: 6, AuthorID: 99, Webhook: true}))
	ok(t, h.DeliverReactionAdd(puffsy.ReactionAdd{ChannelID: lounge, MessageID: 7, MemberID: robot, Bot: true, Emoji: "🎉", MessageAuthorID: ada}))
	reacts(t, h, ada, robot) // a reaction on a bot's message
	if got := board(t, h, ada); strings.Count(got, "<@") != 1 || !strings.Contains(got, "<@42>") {
		t.Errorf("leaderboard is %q, want only ada", got)
	}
	expectXP(t, h, ada, 3) // for reacting; nothing for the bot's reaction
	r := ok(t, h.Run("rank", sdktest.User("member", robot)))
	if !r.Reply.Ephemeral || r.Reply.Content != "Bots don't earn XP." {
		t.Errorf("rank of a bot: got %+v", r.Reply)
	}
}

func TestDiscordsSystemMessagesEarnNothing(t *testing.T) {
	h := levels(t)
	set(t, h, "cooldown", 0)
	chats(t, h, ada)
	before := xpOf(t, h, ada)

	// Discord says, in their names, that ada boosted the Server and grace
	// joined it.
	for i, member := range []puffsy.ID{ada, grace} {
		ok(t, h.DeliverSystemMessage(puffsy.MessageSend{ChannelID: lounge, MessageID: 5000 + puffsy.ID(i), AuthorID: member, SentAt: h.Now()}))
	}

	expectXP(t, h, ada, before)
	if got := board(t, h, ada); strings.Count(got, "<@") != 1 {
		t.Errorf("leaderboard is %q, want only ada", got)
	}
}

func TestABotsReactionEarnsTheAuthorNothing(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 100)
	ok(t, h.DeliverReactionAdd(puffsy.ReactionAdd{ChannelID: lounge, MessageID: 7, MemberID: robot, Bot: true, Emoji: "🎉", MessageAuthorID: ada}))
	expectXP(t, h, ada, 100)
}

func TestAReactionEarnsBothMembersXPOnTheirOwnCooldowns(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 100)

	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 110)
	expectXP(t, h, grace, 3)

	// Both are on cooldown now, but ada's own reacting isn't, nor is chat.
	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 110)
	expectXP(t, h, grace, 3)
	reacts(t, h, ada, grace)
	expectXP(t, h, ada, 113)
	expectXP(t, h, grace, 13)
	chats(t, h, grace)
	if xp := xpOf(t, h, grace); xp < 28 {
		t.Errorf("grace has %d XP, want their message to earn too", xp)
	}

	h.TimePasses(time.Minute)
	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 123)
}

func TestReactingToYourOwnMessageEarnsNothing(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 100)
	reacts(t, h, ada, ada)
	expectXP(t, h, ada, 100)
	reacts(t, h, ada, grace) // and starts no cooldown
	expectXP(t, h, ada, 103)
}

func TestAnAuthorNotOnTheLeaderboardEarnsNothingFromReactions(t *testing.T) {
	h := levels(t)
	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 0)
	if got := board(t, h, grace); strings.Contains(got, "<@42>") {
		t.Errorf("leaderboard is %q, want ada not on it", got)
	}
}

func TestReactionXPIsASetting(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 100)
	set(t, h, "cooldown", 0)
	set(t, h, "reaction-received", 50)
	set(t, h, "reacting", 0)
	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 150)
	expectXP(t, h, grace, 0)

	set(t, h, "reaction-received", 5000) // counts as 100
	set(t, h, "reacting", -5)            // counts as 0
	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 250)
	expectXP(t, h, grace, 0)
}

func TestTheRateScalesXPAnd0PausesIt(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 100)
	set(t, h, "cooldown", 0)
	for _, c := range []struct{ rate, received, reacting int64 }{
		{200, 20, 6},
		{50, 5, 2}, // 1.5 rounds up
		{0, 0, 0},
		{-20, 0, 0},
		{99999, 100, 30}, // counts as 1000
	} {
		set(t, h, "rate", c.rate)
		author, member := xpOf(t, h, ada), xpOf(t, h, grace)
		reacts(t, h, grace, ada)
		expectXP(t, h, ada, author+c.received)
		expectXP(t, h, grace, member+c.reacting)
	}
	set(t, h, "rate", 0)
	before := xpOf(t, h, ada)
	chats(t, h, ada)
	expectXP(t, h, ada, before)
}

func TestTheXPCurve(t *testing.T) {
	h := levels(t)
	for _, c := range []struct {
		xp              int64
		level, progress string
	}{
		{1, "0", "1 of 100 XP to level 1"},
		{99, "0", "99 of 100 XP to level 1"},
		{100, "1", "0 of 155 XP to level 2"},
		{254, "1", "154 of 155 XP to level 2"},
		{255, "2", "0 of 220 XP to level 3"},
		{475, "3", "0 of 295 XP to level 4"},
		// 5·(0²+…+9²) + 50·(0+…+9) + 100·10 = 1,425 + 2,250 + 1,000
		{4674, "9", "954 of 955 XP to level 10"},
		{4675, "10", "0 of 1,100 XP to level 11"},
		{1689242499, "999", "5,040,054 of 5,040,055 XP to level 1,000"},
		{1689242500, "1,000", "top level"},
		{9000000000, "1,000", "top level"},
	} {
		hasXP(t, h, ada, c.xp)
		e := card(t, h, ada)
		if got := field(e, "Level"); got != c.level {
			t.Errorf("%d XP is level %q, want %s", c.xp, got, c.level)
		}
		if got := field(e, "Progress"); !strings.Contains(got, c.progress) {
			t.Errorf("%d XP: progress is %q, want %q", c.xp, got, c.progress)
		}
	}
}

func TestNobodyGoesPastTheTopLevel(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 1689242499)
	if r := chats(t, h, ada); len(r.Messages) != 1 || !strings.Contains(r.Messages[0].Content, "level 1,000") {
		t.Errorf("reaching the top level: got %+v, want it announced", r.Messages)
	}
	h.TimePasses(time.Minute)
	before := xpOf(t, h, ada)
	if r := chats(t, h, ada); len(r.Messages) != 0 {
		t.Errorf("past the top level: got %+v, want nothing announced", r.Messages)
	}
	if xpOf(t, h, ada) <= before {
		t.Error("XP stopped at the top level, want it to keep counting")
	}
}

func TestTheRankCard(t *testing.T) {
	h := levels(t)
	hasXP(t, h, grace, 5000)
	hasXP(t, h, ada, 1234)
	r := ok(t, h.Run("rank", sdktest.AsMember(ada, "ada"))) // their own, with no option
	if r.Reply.Ephemeral || len(r.Reply.Embeds()) != 1 {
		t.Fatalf("got %+v, want one public embed", r.Reply)
	}
	e := r.Reply.Embeds()[0]
	if e.Author == nil || e.Author.Name != "Ada" || e.ThumbnailURL != "https://cdn.example.com/ada.png" {
		t.Errorf("card is of %+v with avatar %q, want Ada and their avatar", e.Author, e.ThumbnailURL)
	}
	if field(e, "XP") != "1,234" || field(e, "Rank") != "#2" {
		t.Errorf("card's fields are %+v, want 1,234 XP and rank 2", e.Fields)
	}
	if got := field(card(t, h, grace), "Rank"); got != "#1" {
		t.Errorf("grace's rank is %q, want #1", got)
	}
}

func TestTheRankOfSomeoneWithoutXPOrNotInTheServer(t *testing.T) {
	h := levels(t)
	if e := card(t, h, ada); e.Description != "<@42> hasn't earned any XP yet." {
		t.Errorf("card without XP is %+v", e)
	}
	r := ok(t, h.Run("rank", sdktest.User("member", 12345)))
	if !r.Reply.Ephemeral || r.Reply.Content != "<@12345> isn't in this server." {
		t.Errorf("rank of someone not here: got %+v", r.Reply)
	}
}

func TestRanksPast1000(t *testing.T) {
	h := levels(t)
	for n := range 999 {
		hasXP(t, h, puffsy.ID(5000+n), 500) // all tied
	}
	hasXP(t, h, ada, 200)
	if got := field(card(t, h, ada), "Rank"); got != "#1,000" {
		t.Errorf("behind 999 members the rank is %q, want #1,000", got)
	}
	hasXP(t, h, 9000, 300)
	if got := field(card(t, h, ada), "Rank"); got != "1,000+" {
		t.Errorf("behind 1,000 members the rank is %q, want 1,000+", got)
	}
}

func TestMembersWhoLeaveKeepTheirXPButDropOffTheLeaderboard(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 500)
	hasXP(t, h, grace, 300)

	h.RemoveMember(ada)
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: ada, Username: "ada"}))
	if got := board(t, h, grace); strings.Contains(got, "<@42>") {
		t.Errorf("after ada left the leaderboard is %q", got)
	}
	if got := field(card(t, h, grace), "Rank"); got != "#1" {
		t.Errorf("grace's rank is %q, want #1", got)
	}
	reacts(t, h, grace, ada) // someone gone earns nothing

	h.AddMember(ada)
	ok(t, h.DeliverMemberJoin(puffsy.MemberJoin{MemberID: ada, Username: "ada"}))
	expectXP(t, h, ada, 500)
	if got := board(t, h, grace); !strings.Contains(got, "<@42>") {
		t.Errorf("after ada came back the leaderboard is %q", got)
	}
}

func TestStrangersComingAndGoingAreNotOnTheLeaderboard(t *testing.T) {
	h := levels(t)
	ok(t, h.DeliverMemberJoin(puffsy.MemberJoin{MemberID: 7, Username: "new"}))
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: 7, Username: "new"}))
	if got := board(t, h, ada); got != "Nobody has earned any XP yet. Chat or react to get started." {
		t.Errorf("leaderboard is %q", got)
	}
}

func TestTheRankCommandNoticesAMissedLeaveOrReturn(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 500)
	h.RemoveMember(ada)
	ok(t, h.Run("rank", sdktest.User("member", ada)))
	if got := board(t, h, grace); strings.Contains(got, "<@42>") {
		t.Errorf("leaderboard still has ada: %q", got)
	}
	h.AddMember(ada)
	expectXP(t, h, ada, 500)
	if got := board(t, h, grace); !strings.Contains(got, "<@42>") {
		t.Errorf("leaderboard is without ada: %q", got)
	}
}

func TestChattingAgainPutsSomeoneBackOnTheLeaderboard(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 500)
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: ada}))
	chats(t, h, ada) // their return was missed
	if got := board(t, h, grace); !strings.Contains(got, "<@42>") {
		t.Errorf("leaderboard is without ada: %q", got)
	}
}

// buttons are a message's buttons by label.
func buttons(rows []puffsy.ActionRow) map[string]puffsy.Button {
	found := map[string]puffsy.Button{}
	for _, row := range rows {
		for _, b := range row.Buttons {
			found[b.Label] = b
		}
	}
	return found
}

func TestTheLeaderboardHasPagesAndMarksWhoeverRanIt(t *testing.T) {
	h := levels(t)
	for n := range 104 {
		hasXP(t, h, puffsy.ID(5000+n), int64(10000-n))
	}
	hasXP(t, h, ada, 50) // 105th

	r := ok(t, h.Run("leaderboard", sdktest.AsMember(ada, "ada")))
	text, bs := r.Reply.Embeds()[0].Description, buttons(r.Reply.Components())
	if lines := strings.Split(text, "\n"); len(lines) != 10 || lines[0] != "1. <@5000> · level 13 · 10,000 XP" {
		t.Errorf("first page is %q", text)
	}
	if !bs["Previous"].Disabled || bs["Next"].Disabled {
		t.Errorf("first page's buttons are %+v, want only Next to work", bs)
	}

	// grace turns the pages, but the mark stays on ada, who ran it.
	for range 10 {
		p := ok(t, h.Press(bs["Next"].CustomID, sdktest.AsMember(grace, "grace")))
		if !p.Edited {
			t.Fatalf("pressing Next: got %+v, want the message edited", p)
		}
		text, bs = p.Edit.Embeds()[0].Description, buttons(p.Edit.Components())
	}
	lines := strings.Split(text, "\n")
	if len(lines) != 5 || lines[0] != "101. <@5100> · level 13 · 9,900 XP" || lines[4] != "**105. <@42> · level 0 · 50 XP** ◀" {
		t.Errorf("last page is %q", text)
	}
	if bs["Previous"].Disabled || !bs["Next"].Disabled {
		t.Errorf("last page's buttons are %+v, want only Previous to work", bs)
	}
	p := ok(t, h.Press(bs["Previous"].CustomID))
	if got := p.Edit.Embeds()[0].Description; !strings.HasPrefix(got, "91. ") || !strings.Contains(got, "100. ") {
		t.Errorf("the page before is %q", got)
	}
}

func TestAShortLeaderboardHasNoButtons(t *testing.T) {
	h := levels(t)
	for n := range 10 {
		hasXP(t, h, puffsy.ID(5000+n), 100)
	}
	if r := ok(t, h.Run("leaderboard")); len(r.Reply.Components()) != 0 {
		t.Errorf("got buttons %+v", r.Reply.Components())
	}
}

func TestAPageThatEmptiedShowsTheFirst(t *testing.T) {
	h := levels(t)
	for n := range 11 {
		hasXP(t, h, puffsy.ID(5000+n), int64(100+n))
	}
	next := buttons(ok(t, h.Run("leaderboard")).Reply.Components())["Next"]
	ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: 5000}))
	if got := ok(t, h.Press(next.CustomID)).Edit.Embeds()[0].Description; !strings.HasPrefix(got, "1. ") {
		t.Errorf("got %q, want the first page", got)
	}
}

func TestAnUnknownButtonSaysToRunTheCommandAgain(t *testing.T) {
	h := levels(t)
	r := ok(t, h.Press("something:else"))
	if !r.Reply.Ephemeral || r.Reply.Content != "That button is from an earlier Release of levels. Run /levels leaderboard again." {
		t.Errorf("got %+v", r)
	}
}

func TestLevellingUpIsAnnouncedWhereItHappened(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 90)
	r := chats(t, h, ada)
	if len(r.Messages) != 1 || r.Messages[0].ChannelID != lounge || r.Messages[0].Content != "🎉 <@42> reached **level 1**!" {
		t.Fatalf("got %+v, want ada's level announced in the lounge", r.Messages)
	}
	h.TimePasses(time.Minute)
	if r := chats(t, h, ada); len(r.Messages) != 0 {
		t.Errorf("without a new level got %+v", r.Messages)
	}
}

func TestAReactionCanAnnounceBothMembers(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 95)
	hasXP(t, h, grace, 98)
	r := reacts(t, h, grace, ada)
	if len(r.Messages) != 2 || !strings.Contains(r.Messages[0].Content, "<@42>") || !strings.Contains(r.Messages[1].Content, "<@43>") {
		t.Errorf("got %+v, want ada's level and grace's", r.Messages)
	}
}

func TestSeveralLevelsAtOnceMakeOneAnnouncement(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 90)
	set(t, h, "rate", 1000)
	set(t, h, "reaction-received", 100)
	r := reacts(t, h, grace, ada) // 1,090 XP
	if len(r.Messages) != 1 || r.Messages[0].Content != "🎉 <@42> reached **level 4**!" {
		t.Errorf("got %+v, want level 4 announced once", r.Messages)
	}
}

func TestWhereToAnnounce(t *testing.T) {
	h := levels(t)
	if err := h.SetChoice("announce", "One channel"); err != nil {
		t.Fatal(err)
	}
	hasXP(t, h, ada, 90)
	if r := chats(t, h, ada); len(r.Messages) != 0 {
		t.Errorf("with no channel picked got %+v, want nothing", r.Messages)
	}
	if err := h.SetChannel("channel", news); err != nil {
		t.Fatal(err)
	}
	hasXP(t, h, ada, 90)
	if r := chats(t, h, ada); len(r.Messages) != 1 || r.Messages[0].ChannelID != news {
		t.Errorf("got %+v, want it in the one channel", r.Messages)
	}
	if err := h.SetChoice("announce", "Off"); err != nil {
		t.Fatal(err)
	}
	hasXP(t, h, ada, 90)
	if r := chats(t, h, ada); len(r.Messages) != 0 {
		t.Errorf("switched off, got %+v", r.Messages)
	}
	if got := field(card(t, h, ada), "Level"); got != "1" {
		t.Errorf("ada is level %s, want 1 all the same", got)
	}
}

// announces is what levels says when ada goes from 95 XP to 105 with this
// message.
func announces(t *testing.T, h *sdktest.Host, message string) string {
	t.Helper()
	if err := h.SetString("message", message); err != nil {
		t.Fatal(err)
	}
	hasXP(t, h, ada, 95)
	r := reacts(t, h, grace, ada)
	if len(r.Messages) != 1 {
		t.Fatalf("got %+v, want one announcement", r)
	}
	return r.Messages[0].Content
}

func TestTheRankCardWithoutALookupShowsWhatsKept(t *testing.T) {
	h := levels(t)
	hasXP(t, h, grace, 500)
	hasXP(t, h, ada, 105)
	h.ForceBusy(1)
	e := card(t, h, ada)
	if e.Description != "<@42>" || field(e, "Level") != "1" || field(e, "XP") != "105" || field(e, "Rank") != "#2" {
		t.Errorf("got %+v, want ada's level, XP and rank, and who it's about", e)
	}
}

func TestYourOwnRankCardNeedsNoLookup(t *testing.T) {
	h := levels(t)
	h.ForceBusy(1)
	r := ok(t, h.Run("rank"))
	if len(r.Reply.Embeds()) != 1 || r.Reply.Embeds()[0].Description != "<@3000> hasn't earned any XP yet." {
		t.Errorf("got %+v, want it to say they have no XP yet", r.Reply)
	}
}

// Without XP to show they may be a bot, and off the leaderboard they may have
// left: only a lookup can tell.
func TestTheRankCardSaysToTryAgainWhenOnlyALookupCanTell(t *testing.T) {
	for name, prepare := range map[string]func(h *sdktest.Host){
		"no XP kept": func(*sdktest.Host) {},
		"left the Server": func(h *sdktest.Host) {
			hasXP(t, h, ada, 105)
			ok(t, h.DeliverMemberLeave(puffsy.MemberLeave{MemberID: ada}))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := levels(t)
			prepare(h)
			h.ForceBusy(1)
			r := ok(t, h.Run("rank", sdktest.User("member", ada)))
			if !r.Reply.Ephemeral || r.Reply.Content != "puffsy is too busy to look them up just now. Try again in a moment." {
				t.Errorf("got %+v, want it to say to try again, privately", r.Reply)
			}
		})
	}
}

func TestTheMessagesPlaceholders(t *testing.T) {
	h := levels(t)
	got := announces(t, h, "{member} {name} {level} {xp} [{role}] {server} {Level}")
	if want := "<@42> Ada 1 105 [] {server} {Level}"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestANameCantFormatPingOrFillIn(t *testing.T) {
	h := levels(t)
	h.SetMember(puffsy.ServerMember{ID: ada, DisplayName: "**{level}** <@43> @everyone"})
	got := announces(t, h, "{name}")
	if strings.Contains(got, "<@43>") || strings.Contains(got, "@everyone") || !strings.Contains(got, `\*\*{level}\*\*`) {
		t.Errorf("got %q, want the name as plain text", got)
	}
}

func TestANameIsWrittenAsItIs(t *testing.T) {
	h := levels(t)
	h.SetMember(puffsy.ServerMember{ID: ada, DisplayName: "- # (ada) https://example.com"})
	if got, want := announces(t, h, "{name}"), `\- \# \(ada\) https\://example.com`; got != want {
		t.Errorf("got %q, want %q, which formats and links nothing", got, want)
	}
}

func TestABlankAnnouncementIsLeftOut(t *testing.T) {
	h := levels(t)
	if err := h.SetString("message", " {role} "); err != nil { // no role comes with this level
		t.Fatal(err)
	}
	hasXP(t, h, ada, 95)
	if r := reacts(t, h, grace, ada); len(r.Messages) != 0 || len(r.Logs) != 0 {
		t.Errorf("got %+v, want nothing sent and nothing to log", r)
	}
}

func TestANameThatCantBeLookedUp(t *testing.T) {
	h := levels(t)
	h.RemoveMember(ada)
	if got := announces(t, h, "Well done {name}"); got != "Well done <@42>" {
		t.Errorf("without a name got %q, want a mention", got)
	}
	hasXP(t, h, ada, 95)
	if r := chats(t, h, ada); len(r.Messages) != 1 || r.Messages[0].Content != "Well done user42" {
		t.Errorf("got %+v, want the username the Event had", r.Messages)
	}
}

func TestALongAnnouncementIsCut(t *testing.T) {
	h := levels(t)
	got := []rune(announces(t, h, strings.Repeat("{xp}", 500)))
	if len(got) != 1500 {
		t.Fatalf("got %d characters, want 1500", len(got))
	}
	got = []rune(announces(t, h, strings.Repeat("{member}", 250)))
	if len(got) != 1250 {
		t.Fatalf("got %d characters, want 1250", len(got))
	}
	h.SetMember(puffsy.ServerMember{ID: ada, DisplayName: strings.Repeat("é", 32)})
	got = []rune(announces(t, h, strings.Repeat("{name}", 300)))
	if len(got) != 2000 || got[1999] != '…' {
		t.Errorf("got %d characters ending in %q, want 2000 ending in …", len(got), got[len(got)-1])
	}
}

func TestXPStandsWhenTheAnnouncementFails(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 95)
	h.ForceBusy(1)
	r := reacts(t, h, grace, ada)
	if len(r.Messages) != 0 || len(r.Logs) == 0 {
		t.Errorf("got %+v, want nothing sent and a line logged", r)
	}
	expectXP(t, h, ada, 105)
	expectXP(t, h, grace, 3)
	h.TimePasses(time.Minute)
	if r := reacts(t, h, grace, ada); len(r.Messages) != 0 {
		t.Errorf("got %+v, want no late announcement", r.Messages)
	}
}

func TestAnnouncementsPastTheBudgetAreDroppedAndXPStands(t *testing.T) {
	h := levels(t)
	set(t, h, "cooldown", 0)
	for n := range 300 {
		hasXP(t, h, puffsy.ID(5000+n), 95)
		if r := chats(t, h, puffsy.ID(5000+n)); len(r.Messages) != 1 {
			t.Fatalf("announcement %d: got %+v, want it sent", n+1, r)
		}
	}
	hasXP(t, h, ada, 95)
	if r := chats(t, h, ada); len(r.Messages) != 0 || len(r.Logs) == 0 {
		t.Errorf("past the Budget: got %+v, want nothing sent and a line logged", r)
	}
	if xp := xpOf(t, h, ada); xp < 110 {
		t.Errorf("ada has %d XP, want what the message earned", xp)
	}
}

func TestXPSurvivesSomeoneElseWritingAtTheSameTime(t *testing.T) {
	h := levels(t)
	hasXP(t, h, ada, 100)
	h.ForceConflicts(2)
	reacts(t, h, grace, ada)
	expectXP(t, h, ada, 110)
}

func TestWhatTheManifestAsksFor(t *testing.T) {
	m := sdktest.New(t, Module).Manifest()
	for _, c := range m.Capabilities {
		if c == puffsy.ReadMessageContent {
			t.Error("the Module asks to read messages")
		}
	}
	ranged := regexp.MustCompile(`\(\d+ to \d+\)$`)
	for _, s := range m.Settings {
		if s.Type == puffsy.IntegerSetting && !ranged.MatchString(s.Description) {
			t.Errorf("%s's description %q doesn't end with its range", s.Name, s.Description)
		}
	}
}
