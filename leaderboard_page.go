package main

import (
	"errors"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// topMembers is how many members the Leaderboard Page shows.
const topMembers = 10

// mostXP is the most XP the form takes at once, well past the top level.
const mostXP = 10_000_000_000

// showLeaderboard draws the Leaderboard Page: the members with the most XP,
// the XP earned each day, and a form that changes a member's.
func showLeaderboard(v *puffsy.PageView) ([]puffsy.Block, error) {
	top, err := standings(v, 0, topMembers)
	if err != nil {
		return nil, err
	}
	daily, err := dailyChart(v)
	if err != nil {
		return nil, err
	}
	var blocks []puffsy.Block
	if len(top) == 0 {
		blocks = append(blocks, puffsy.Paragraph(puffsy.Text(nobodyYet)))
	} else {
		var rows []puffsy.TableRow
		for _, doc := range top {
			member, _ := doc.Member("member")
			xp := xpIn(doc)
			level, _ := levelAt(xp)
			rows = append(rows, puffsy.Row(puffsy.MemberCell(member), puffsy.NumberCell(level), puffsy.NumberCell(xp)))
		}
		blocks = append(blocks,
			puffsy.Heading(2, puffsy.Text("Top members")),
			puffsy.Table([]string{"Member", "Level", "XP"}, rows...))
	}
	if len(top) > 0 || daily.Chart != nil { // one sentence about nobody is enough
		blocks = append(blocks, daily)
	}
	var options []string
	for _, a := range adjustments {
		options = append(options, a.name)
	}
	return append(blocks, puffsy.FormBlock(puffsy.Form{
		Action:      "change",
		Title:       "Change a member's XP or level",
		Description: "Nothing is announced, and the chart leaves it out. Reward roles follow the new level.",
		Submit:      "Change",
		Fields: []puffsy.Field{
			puffsy.MemberField("member", "Member").Required(),
			puffsy.ChoiceField("change", "What to do", options...).Describe("Changing the level puts them at its start").Required(),
			puffsy.NumberField("amount", "How much").Describe("How much XP or how many levels, or the XP or level to set").Required(),
		},
	})), nil
}

// adjustment is one of the changes the form makes.
type adjustment struct {
	name        string
	least, most int64 // what the amount may be
	// to is the XP a member with this much has afterwards.
	to func(xp, amount int64) int64
}

var adjustments = []adjustment{
	{"Add XP", 1, mostXP, func(xp, n int64) int64 { return xp + n }},
	{"Remove XP", 1, mostXP, func(xp, n int64) int64 { return max(xp-n, 0) }},
	{"Set XP", 0, mostXP, func(_, n int64) int64 { return n }},
	{"Add levels", 1, topLevel, func(xp, n int64) int64 {
		level, _ := levelAt(xp)
		return max(xp, xpFor(min(level+n, topLevel))) // they may be past the top level's start
	}},
	{"Remove levels", 1, topLevel, func(xp, n int64) int64 {
		level, _ := levelAt(xp)
		return xpFor(max(level-n, 0))
	}},
	{"Set level", 0, topLevel, func(_, n int64) int64 { return xpFor(n) }},
}

// changeMember answers the Leaderboard Page's form.
func changeMember(s *puffsy.PageSubmit) (puffsy.Submitted, error) {
	picked := s.Values.Text("change")
	for _, a := range adjustments {
		if a.name == picked {
			return adjust(s, a)
		}
	}
	return puffsy.Submitted{}, errors.New("unknown change " + picked)
}

func adjust(s *puffsy.PageSubmit, a adjustment) (puffsy.Submitted, error) {
	member, _ := s.Values.ID("member")
	amount, _ := s.Values.Number("amount")
	if amount < a.least || amount > a.most {
		return puffsy.Problems(puffsy.FieldProblem("amount", "Pick a number from "+commas(a.least)+" to "+commas(a.most)+".")), nil
	}
	m, err := s.LookUpMember(member)
	switch {
	case puffsy.IsCode(err, puffsy.CodeNotAMember):
		return puffsy.Problems(puffsy.FieldProblem("member", "They aren't in this server.")), nil
	case puffsy.IsCode(err, puffsy.CodeBusy), puffsy.IsCode(err, puffsy.CodeUnavailable):
		return puffsy.Problems(puffsy.FormProblem("puffsy was too busy just then, so nothing changed. Try again.")), nil
	case err != nil:
		return puffsy.Submitted{}, err
	case m.Bot:
		return puffsy.Problems(puffsy.FieldProblem("member", "Bots don't earn XP.")), nil
	}
	settings, err := readSettings(s)
	if err != nil {
		return puffsy.Submitted{}, err
	}
	var before, after int64
	err = changeXP(s, settings, xpChange{member: member}, func(doc *puffsy.Document) error {
		before = xpIn(doc)
		after = a.to(before, amount)
		if after == before {
			return errNothing
		}
		doc.Unset("gone") // they're here, even if their return was missed
		setXP(doc, after)
		return nil
	})
	if err != nil {
		return puffsy.Submitted{}, err
	}
	level, _ := levelAt(after)
	have := commas(after) + " XP, level " + commas(level) + "."
	if after == before {
		return puffsy.Problems(puffsy.FormProblem("That changes nothing: they have " + have)), nil
	}
	return puffsy.Done("Saved. They now have " + have), nil
}
