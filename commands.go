package main

import (
	"strconv"
	"strings"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// The embeds' colours: lavender, and grey when there's nothing to show yet.
const (
	lavender = 0xA98AE8
	grey     = 0x99AAB5
)

// pageSize is how many members a page of the leaderboard shows.
const pageSize = 10

// nobodyYet is what an empty leaderboard says, here and on its Page.
const nobodyYet = "Nobody has earned any XP yet. Chat or react to get started."

// pagePrefix starts the custom ID of the leaderboard's buttons. The page
// to turn to follows, counting from 0, and then the ID of whoever ran the
// Command, whose line stays marked whoever turns the page.
const pagePrefix = "leaderboard:"

// rank shows a member's card, without their name and avatar when puffsy
// can't look them up right now.
func rank(i *puffsy.Interaction) error {
	id, ok := i.User("member")
	if !ok {
		id = i.Member.ID
	}
	m, err := i.LookUpMember(id)
	if puffsy.IsCode(err, puffsy.CodeNotAMember) {
		if err := setGone(i, id, true); err != nil { // in case puffsy missed them leaving
			return err
		}
		return i.ReplyEphemeral(puffsy.Mention(id) + " isn't in this server.")
	}
	// Any other error only means puffsy can't tell right now.
	found := err == nil
	if found && m.Bot {
		return i.ReplyEphemeral("Bots don't earn XP.")
	}
	if found || id == i.Member.ID {
		if err := setGone(i, id, false); err != nil { // or coming back
			return err
		}
	}
	doc, err := i.Collection("members").Get(id.String())
	if err != nil {
		return err
	}
	xp := xpIn(doc)
	if gone, _ := doc.Bool("gone"); !found && id != i.Member.ID && (gone || xp == 0) {
		// Whether they left, or are a bot, takes a lookup to know.
		return i.ReplyEphemeral("puffsy is too busy to look them up just now. Try again in a moment.")
	}
	if xp == 0 {
		return i.ReplyWith(nothingYet(puffsy.Mention(id) + " hasn't earned any XP yet."))
	}
	place, err := rankOf(i, doc)
	if err != nil {
		return err
	}
	s, err := readSettings(i)
	if err != nil {
		return err
	}
	voice, err := voiceToday(i, s, doc)
	if err != nil {
		return err
	}
	level, into := levelAt(xp)
	next, err := nextReward(i, level)
	if err != nil {
		return err
	}
	card := puffsy.Embed{
		Color: lavender,
		Fields: []puffsy.EmbedField{
			{Name: "Level", Value: commas(level), Inline: true},
			{Name: "Rank", Value: place, Inline: true},
			{Name: "XP", Value: commas(xp), Inline: true},
			{Name: "Progress", Value: progress(level, into)},
		},
	}
	if found {
		card.Author, card.ThumbnailURL = &puffsy.EmbedAuthor{Name: m.DisplayName}, m.AvatarURL
	} else {
		card.Description = puffsy.Mention(id)
	}
	if voice != "" {
		card.Fields = append(card.Fields, puffsy.EmbedField{Name: "Voice today", Value: voice, Inline: true})
	}
	card.Fields = append(card.Fields, next...)
	return i.ReplyWith(puffsy.Message{Embeds: []puffsy.Embed{card}})
}

// progress is how far into a level a member is, as a bar and in numbers.
func progress(level, into int64) string {
	if level == topLevel {
		return "That's the top level!"
	}
	const width = 12
	need := toNext(level)
	full := int(into * width / need)
	return strings.Repeat("▰", full) + strings.Repeat("▱", width-full) + "\n" +
		commas(into) + " of " + commas(need) + " XP to level " + commas(level+1)
}

// nothingYet is an answer that has nothing to show.
func nothingYet(text string) puffsy.Message {
	return puffsy.Message{Embeds: []puffsy.Embed{{Color: grey, Description: text}}}
}

// leaderboard shows the first page of who has the most XP.
func leaderboard(i *puffsy.Interaction) error {
	msg, err := leaderboardPage(i, 0, i.Member.ID)
	if err != nil {
		return err
	}
	return i.ReplyWith(msg)
}

// turnPage shows another page of the leaderboard in the same message.
func turnPage(c *puffsy.ComponentInteraction) error {
	page, viewer, ok := readPageID(c.CustomID)
	if !ok {
		return c.ReplyEphemeral("That button is from an earlier Release of levels. Run /levels leaderboard again.")
	}
	msg, err := leaderboardPage(c, page, viewer)
	if err != nil {
		return err
	}
	return c.Edit(msg)
}

func pageID(page int, viewer puffsy.ID) string {
	return pagePrefix + strconv.Itoa(page) + ":" + viewer.String()
}

func readPageID(customID string) (page int, viewer puffsy.ID, ok bool) {
	rest, ok := strings.CutPrefix(customID, pagePrefix)
	if !ok {
		return 0, 0, false
	}
	number, who, _ := strings.Cut(rest, ":")
	page, err := strconv.Atoi(number)
	id, err2 := strconv.ParseUint(who, 10, 64)
	return page, puffsy.ID(id), err == nil && err2 == nil && page >= 0
}

// leaderboardPage is a page of the leaderboard, with viewer's line marked,
// or the first page when that one has nobody on it any more.
func leaderboardPage(c caller, page int, viewer puffsy.ID) (puffsy.Message, error) {
	docs, err := standings(c, page*pageSize, pageSize+1) // one more says whether there's a next page
	if err != nil {
		return puffsy.Message{}, err
	}
	if len(docs) == 0 {
		if page > 0 {
			return leaderboardPage(c, 0, viewer)
		}
		return nothingYet(nobodyYet), nil
	}
	more := len(docs) > pageSize
	if more {
		docs = docs[:pageSize]
	}
	var lines []string
	for n, doc := range docs {
		member, _ := doc.Member("member")
		xp := xpIn(doc)
		level, _ := levelAt(xp)
		line := commas(int64(page*pageSize+n+1)) + ". " + puffsy.Mention(member) + " · level " + commas(level) + " · " + commas(xp) + " XP"
		if member == viewer {
			line = "**" + line + "** ◀"
		}
		lines = append(lines, line)
	}
	msg := puffsy.Message{Embeds: []puffsy.Embed{{
		Color:       lavender,
		Title:       "Leaderboard",
		Description: strings.Join(lines, "\n"),
	}}}
	if page > 0 || more {
		msg.Components = []puffsy.ActionRow{{Buttons: []puffsy.Button{
			{Label: "Previous", CustomID: pageID(max(page-1, 0), viewer), Disabled: page == 0},
			{Label: "Next", CustomID: pageID(page+1, viewer), Disabled: !more},
		}}}
	}
	return msg, nil
}
