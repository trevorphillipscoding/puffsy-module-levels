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
