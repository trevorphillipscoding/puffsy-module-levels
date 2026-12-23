package main

import (
	"errors"
	"strconv"
	"strings"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// This file is where XP is earned and stored, and where whatever follows
// from a member's new XP happens.
//
// A member's document in the "members" Collection holds:
//   - member, their ID;
//   - xp, all they've earned;
//   - gone, set while they're not in the Server;
//   - <activity>_at, when each activity last earned them XP, in Unix
//     milliseconds, for its cooldown (voice has a daily limit instead: see
//     voice.go);
//   - last_message, the last message that earned them XP;
//   - rewarded, which reward role they were last given (see followLevel);
//   - standing, their place on the leaderboard (see place). Only members on
//     the leaderboard have it.

// topLevel is the highest level there is. XP keeps counting past it.
const topLevel = 1000

// toNext is the XP it takes to go from level to the next.
func toNext(level int64) int64 { return 5*level*level + 50*level + 100 }

// levelAt is the level this much XP reaches, and how much of it counts
// toward the next.
func levelAt(xp int64) (level, into int64) {
	for level < topLevel && xp >= toNext(level) {
		xp -= toNext(level)
		level++
	}
	return level, xp
}

// xpFor is the least XP that reaches level.
func xpFor(level int64) int64 {
	var xp int64
	for l := range level {
		xp += toNext(l)
	}
	return xp
}

// activity is something that earns XP. Each has its own cooldown, but for
// talking.
type activity string

const (
	chatting       activity = "chatting"
	reacting       activity = "reacting"
	beingReactedTo activity = "reacted_to"
	talking        activity = "talking"
)

// gain is XP a member may be about to earn.
type gain struct {
	member   puffsy.ID
	username string // "" when the Event didn't say
	by       activity
	xp       int64     // before the XP rate
	message  puffsy.ID // the message that earned it, or 0; one that's delivered twice counts once
	where    puffsy.ID // the channel it happened in

	// leaving is set when they may have left the Server. They earn it all the
	// same, but it doesn't put them back on the leaderboard.
	leaving bool

	// count is for an activity with a limit of its own, instead of xp and the
	// cooldown. It returns the XP, before the XP rate, and records in the
	// member's document what it counted.
	count func(*puffsy.Document) int64
}

// errNothing stops a change that wouldn't change anything.
var errNothing = errors.New("nothing to change")

// earn gives a member the XP they gained, at the Server's XP rate, unless
// the activity's cooldown isn't over. Every activity earns through here.
func earn(c caller, s settings, g gain) error {
	xp := s.atRate(g.xp)
	if g.count == nil && xp == 0 {
		return nil
	}
	now := c.Now().UnixMilli()
	at := string(g.by) + "_at"
	ch := xpChange{member: g.member, username: g.username, by: g.by, where: g.where}
	return changeXP(c, s, ch, func(doc *puffsy.Document) error {
		if _, onBoard := doc.String("standing"); g.by == beingReactedTo && !onBoard {
			// An Event doesn't say whether the author is a bot, or still here.
			return errNothing
		}
		if g.count != nil {
			if xp = s.atRate(g.count(doc)); xp == 0 {
				return errNothing
			}
		} else {
			if last, ok := doc.Int(at); ok && now-last < s.cooldown*1000 {
				return errNothing
			}
			doc.SetInt(at, now)
		}
		if g.message != 0 {
			if last, _ := doc.Int("last_message"); last == int64(g.message) {
				return errNothing
			}
			doc.SetInt("last_message", int64(g.message))
		}
		if !g.leaving {
			doc.Unset("gone") // they're here, even if their return was missed
		}
		setXP(doc, xpIn(doc)+xp)
		return nil
	})
}

// atRate is XP at the Server's XP rate, to the nearest whole XP.
func (s settings) atRate(xp int64) int64 { return max((xp*s.rate+50)/100, 0) }

// xpChange is a change to a member's XP. Whoever makes it says who, how and
// where; changeXP fills in the rest once it's stored.
type xpChange struct {
	member   puffsy.ID
	username string    // "" when unknown
	by       activity  // "" when a Server Admin changed it, which isn't daily XP
	where    puffsy.ID // the channel it happened in, or 0 to announce nothing

	before, after int64            // their XP
	doc           *puffsy.Document // their document, as stored
}

// changeXP stores a change to a member's XP and then does what follows from
// it. Every change goes through here. change sets the XP with setXP, or
// returns errNothing to leave the document as it was; it may run more than
// once.
func changeXP(c caller, s settings, ch xpChange, change func(*puffsy.Document) error) error {
	doc, err := c.Collection("members").Update(ch.member.String(), func(doc *puffsy.Document) error {
		ch.before = xpIn(doc)
		doc.SetMember("member", ch.member)
		return change(doc)
	})
	if err == errNothing {
		return nil
	}
	if err != nil {
		return err
	}
	ch.after, ch.doc = xpIn(doc), doc
	xpChanged(c, s, ch)
	return nil
}

// xpChanged does what follows from a member's new XP. The XP is stored and
// stands, so a problem in here is logged and never returned.
func xpChanged(c caller, s settings, ch xpChange) {
	if ch.by != "" {
		if err := addToday(c, ch.by, ch.after-ch.before); err != nil {
			_ = c.Log("couldn't count today's XP: " + err.Error())
		}
	}
	rewarded, _ := ch.doc.String("rewarded")
	given := followLevel(c, ch.member, ch.after, rewarded)
	was, _ := levelAt(ch.before)
	level, _ := levelAt(ch.after)
	if level > was && ch.where != 0 {
		announceLevel(c, s, ch, level, given)
	}
}

func xpIn(doc *puffsy.Document) int64 {
	xp, _ := doc.Int("xp")
	return xp
}

// setXP sets a member's XP, and their place on the leaderboard with it.
func setXP(doc *puffsy.Document, xp int64) {
	doc.SetInt("xp", max(xp, 0))
	place(doc)
}

// place gives a member their place on the leaderboard, or none when they're
// gone or have no XP. A query sorts on one field and can't carry on after a
// tie, so a place is the XP and then the member's ID, both padded to sort as
// numbers: no two are the same.
func place(doc *puffsy.Document) {
	gone, _ := doc.Bool("gone")
	xp := xpIn(doc)
	if gone || xp == 0 {
		doc.Unset("standing")
		return
	}
	doc.SetString("standing", padded(strconv.FormatInt(xp, 10))+":"+padded(doc.ID))
}

func padded(digits string) string {
	const width = 20 // the longest a member's ID gets
	return strings.Repeat("0", max(width-len(digits), 0)) + digits
}

// setGone records that a member left or came back. Someone who never earned
// XP has nothing to record.
func setGone(c caller, member puffsy.ID, gone bool) error {
	_, err := c.Collection("members").Update(member.String(), func(doc *puffsy.Document) error {
		if was, _ := doc.Bool("gone"); doc.Revision == 0 || was == gone {
			return errNothing
		}
		doc.SetBool("gone", gone)
		doc.Unset("rewarded") // they left every role behind
		place(doc)
		return nil
	})
	if err == errNothing {
		return nil
	}
	return err
}

// standings are the members on the leaderboard from place skip on, most XP
// first, at most n of them.
func standings(c caller, skip, n int) ([]*puffsy.Document, error) {
	query := puffsy.ByString("standing").Descending()
	var found []*puffsy.Document
	for seen := 0; seen < skip+n; {
		limit := min(skip+n-seen, puffsy.MaxQueryResults)
		docs, err := c.Collection("members").Query(query.Limit(limit))
		if err != nil {
			return nil, err
		}
		for _, doc := range docs {
			if seen >= skip {
				found = append(found, doc)
			}
			seen++
		}
		if len(docs) < limit {
			break
		}
		last, _ := docs[len(docs)-1].String("standing")
		query = puffsy.ByString("standing").LessThan(last).Descending()
	}
	return found, nil
}

// maxRank is the last rank that's counted; further down is "1,000+", so a
// card never reads more than this many members.
const maxRank = 1000

// rankOf is how a member on the leaderboard ranks, such as #12.
func rankOf(c caller, doc *puffsy.Document) (string, error) {
	from, _ := doc.String("standing")
	ahead := 0
	for ahead < maxRank {
		docs, err := c.Collection("members").Query(puffsy.ByString("standing").GreaterThan(from).Limit(puffsy.MaxQueryResults))
		if err != nil {
			return "", err
		}
		ahead += len(docs)
		if len(docs) < puffsy.MaxQueryResults {
			return "#" + commas(int64(ahead+1)), nil
		}
		from, _ = docs[len(docs)-1].String("standing")
	}
	return commas(maxRank) + "+", nil
}
