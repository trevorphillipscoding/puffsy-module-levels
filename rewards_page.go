package main

import (
	"errors"
	"slices"
	"strconv"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// showRewards draws the Reward roles Page: the rewards, each with a button
// to remove it, a form to add one, and what lately went wrong with them.
func showRewards(v *puffsy.PageView) ([]puffsy.Block, error) {
	rs, err := readRewards(v)
	if err != nil {
		return nil, err
	}
	blocks, err := showProblems(v)
	if err != nil {
		return nil, err
	}
	if len(rs.list) == 0 {
		blocks = append(blocks, puffsy.Paragraph(puffsy.Text("There are no reward roles yet. Add the first one below.")))
	} else {
		var rows []puffsy.TableRow
		for _, r := range rs.list {
			rows = append(rows, puffsy.Row(
				puffsy.NumberCell(r.level),
				puffsy.RoleCell(r.role),
				puffsy.ButtonCell(puffsy.DestructiveButton("Remove", "remove",
					"Remove this reward? Members who have the role keep it.", map[string]string{"role": r.role.String()})),
			))
		}
		blocks = append(blocks, puffsy.Table([]string{"Level", "Role", "Remove"}, rows...))
	}
	return append(blocks,
		puffsy.FormBlock(puffsy.Form{
			Action:      "add",
			Title:       "Add a reward",
			Description: "Members hold only the highest reward they've reached. Pick a role you give out no other way: levels takes it from members whose level doesn't call for it.",
			Submit:      "Add reward",
			Fields: []puffsy.Field{
				puffsy.NumberField("level", "Level").Describe("The level that earns the role (1 to 1000)").Required(),
				puffsy.RoleField("role", "Role").Describe("It must sit below puffsy's own role").Required(),
			},
		}),
		puffsy.Paragraph(puffsy.Text("Members' roles catch up the next time their XP changes. puffsy needs Discord's Manage Roles permission, and its own role must sit above every reward in Server Settings → Roles.")),
	), nil
}

// changeRewards answers the Reward roles Page's form and buttons.
func changeRewards(s *puffsy.PageSubmit) (puffsy.Submitted, error) {
	switch s.Action {
	case "add":
		level, _ := s.Values.Number("level")
		role, _ := s.Values.ID("role")
		return addReward(s, reward{level, role})
	case "remove":
		return removeReward(s)
	}
	return puffsy.Submitted{}, errors.New("unknown action " + s.Action)
}

// errProblem stops a change to the rewards that breaks a rule.
var errProblem = errors.New("the change breaks a rule")

func addReward(s *puffsy.PageSubmit, add reward) (puffsy.Submitted, error) {
	switch {
	case add.level < 1 || add.level > topLevel:
		return puffsy.Problems(puffsy.FieldProblem("level", "Pick a level from 1 to "+commas(topLevel)+".")), nil
	case add.role == s.ServerID: // @everyone has the Server's ID
		return puffsy.Problems(puffsy.FieldProblem("role", "Everyone has @everyone already. Pick another role.")), nil
	}
	var problem puffsy.Problem
	_, err := s.Collection(rewardsCollection).Update(rewardsDoc, func(doc *puffsy.Document) error {
		list := rewardsIn(doc).list
		for _, r := range list {
			switch {
			case r.level == add.level:
				problem = puffsy.FieldProblem("level", "Level "+commas(r.level)+" has a reward already. Remove that one first.")
				return errProblem
			case r.role == add.role:
				problem = puffsy.FieldProblem("role", "That role is the reward for level "+commas(r.level)+" already.")
				return errProblem
			}
		}
		if len(list) >= maxRewards {
			problem = puffsy.FormProblem("There can be at most " + strconv.Itoa(maxRewards) + " rewards. Remove one first.")
			return errProblem
		}
		setRewards(doc, append(list, add))
		return nil
	})
	if err == errProblem {
		return puffsy.Problems(problem), nil
	}
	if err != nil {
		return puffsy.Submitted{}, err
	}
	return puffsy.Done("Reward added."), nil
}

// removeReward removes the reward whose Remove button was pressed. Its role
// stays with whoever has it.
func removeReward(s *puffsy.PageSubmit) (puffsy.Submitted, error) {
	// Untrusted: only a reward's own role finds one.
	is := func(r reward) bool { return r.role.String() == s.Params["role"] }
	_, err := s.Collection(rewardsCollection).Update(rewardsDoc, func(doc *puffsy.Document) error {
		list := rewardsIn(doc).list
		if !slices.ContainsFunc(list, is) {
			return errProblem
		}
		setRewards(doc, slices.DeleteFunc(list, is))
		return nil
	})
	if err == errProblem {
		return puffsy.Problems(puffsy.FormProblem("That reward was removed already.")), nil
	}
	if err != nil {
		return puffsy.Submitted{}, err
	}
	if err := s.Collection(problemsCollection).Delete(s.Params["role"]); err != nil {
		return puffsy.Submitted{}, err
	}
	return puffsy.Done("Reward removed."), nil
}
