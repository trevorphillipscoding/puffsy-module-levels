package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// This file is the reward roles: which there are, and giving and taking
// them as members' levels change.

// maxRewards is the most reward roles a Server can have.
const maxRewards = 25

// reward is a role members hold from a level on, until the next reward.
type reward struct {
	level int64
	role  puffsy.ID
}

// rewards are a Server's reward roles, lowest level first. No two share a
// level or a role.
//
// They're all in one document, so that two Server Admins adding at once
// can't get past the limit, and a member's new XP costs one read.
type rewards struct {
	list     []reward
	revision int64 // changes whenever the rewards do
}

const (
	rewardsCollection = "rewards"
	rewardsDoc        = "all"
)

func rewardsIn(doc *puffsy.Document) rewards {
	text, _ := doc.String("list")
	rs := rewards{revision: doc.Revision}
	for entry := range strings.FieldsSeq(text) {
		level, role, _ := strings.Cut(entry, ":")
		l, err := strconv.ParseInt(level, 10, 64)
		id, err2 := strconv.ParseUint(role, 10, 64)
		if err == nil && err2 == nil {
			rs.list = append(rs.list, reward{l, puffsy.ID(id)})
		}
	}
	return rs
}

// setRewards writes the list as text, such as "5:301 10:302".
func setRewards(doc *puffsy.Document, list []reward) {
	slices.SortFunc(list, func(a, b reward) int { return cmp.Compare(a.level, b.level) })
	var entries []string
	for _, r := range list {
		entries = append(entries, strconv.FormatInt(r.level, 10)+":"+r.role.String())
	}
	doc.SetString("list", strings.Join(entries, " "))
}

func readRewards(c caller) (rewards, error) {
	doc, err := c.Collection(rewardsCollection).Get(rewardsDoc)
	if err != nil {
		return rewards{}, err
	}
	return rewardsIn(doc), nil
}

// at is the reward a member on this level holds: the highest they've
// reached, or the zero reward.
func (rs rewards) at(level int64) reward {
	var held reward
	for _, r := range rs.list {
		if r.level <= level {
			held = r
		}
	}
	return held
}

// followLevel gives a member the reward their XP calls for and takes the
// others from them, and returns the role it gave, or 0. It touches no role
// that isn't a reward.
//
// settled is the member's "rewarded" field: which rewards, and which of
// them, their roles were last made to follow. While neither has changed
// there's nothing to do, so earning XP rarely looks a member up. It's stored
// only once every role is right, so whatever failed is tried again the next
// time they earn XP. Their XP stands whatever happens, so a problem is
// logged and never returned.
func followLevel(c caller, member puffsy.ID, xp int64, settled string) (given puffsy.ID) {
	rs, err := readRewards(c)
	if err != nil {
		_ = c.Log("couldn't read the reward roles: " + err.Error())
		return 0
	}
	if len(rs.list) == 0 {
		return 0
	}
	level, _ := levelAt(xp)
	want := rs.at(level)
	settling := strconv.FormatInt(rs.revision, 10) + ":" + want.role.String()
	if settled == settling {
		return 0
	}
	m, err := c.LookUpMember(member)
	if err != nil {
		if !puffsy.IsCode(err, puffsy.CodeNotAMember) {
			_ = c.Log("couldn't look up a member for their reward role: " + err.Error())
		}
		return 0
	}
	holds := func(role puffsy.ID) bool { return slices.Contains(m.Roles, role) }

	done, without := true, false // without the reward they should have
	if want.role != 0 && !holds(want.role) {
		if err := c.AddRole(member, want.role); err != nil {
			_ = c.Log("couldn't give a reward role: " + err.Error())
			done, without = false, true
		} else {
			given = want.role
		}
	}
	for _, r := range rs.list {
		if r == want || !holds(r.role) {
			continue
		}
		if without && r.level < want.level {
			continue // better the reward before than none
		}
		if err := c.RemoveRole(member, r.role); err != nil {
			_ = c.Log("couldn't take a reward role: " + err.Error())
			done = false
		}
	}
	if done {
		_, err := c.Collection("members").Update(member.String(), func(doc *puffsy.Document) error {
			if doc.Revision == 0 {
				return errNothing
			}
			doc.SetString("rewarded", settling)
			return nil
		})
		if err != nil && err != errNothing {
			_ = c.Log("couldn't note a member's reward role: " + err.Error())
		}
	}
	return given
}

// giveBack gives a member who came back the reward they had.
func giveBack(c caller, member puffsy.ID) error {
	doc, err := c.Collection("members").Get(member.String())
	if err != nil {
		return err
	}
	if xp := xpIn(doc); xp > 0 {
		followLevel(c, member, xp, "") // leaving cost them every role
	}
	return nil
}

// roleMention shows a role by name. It pings nobody, since levels doesn't
// ask to mention roles.
func roleMention(role puffsy.ID) string { return "<@&" + role.String() + ">" }

// announceLevel announces a new level, and the reward role given with it, if
// any: a message that doesn't say {role} gets a sentence that does.
func announceLevel(c caller, s settings, ch xpChange, level int64, given puffsy.ID) {
	text, _ := s.String("message") // has a default, so it's always there
	role := ""
	if given != 0 {
		role = roleMention(given)
		if !strings.Contains(text, "{role}") {
			text += " They earned {role}."
		}
	}
	announce(c, s.Settings, text, ch.member, ch.username, ch.where,
		"{level}", commas(level), "{xp}", commas(ch.after), "{role}", role)
}

// nextReward is the rank card's field for the next reward after a level, or
// none when there isn't one.
func nextReward(c caller, level int64) ([]puffsy.EmbedField, error) {
	rs, err := readRewards(c)
	if err != nil {
		return nil, err
	}
	for _, r := range rs.list {
		if r.level > level {
			return []puffsy.EmbedField{{Name: "Next reward", Value: roleMention(r.role) + " at level " + commas(r.level)}}, nil
		}
	}
	return nil, nil
}
