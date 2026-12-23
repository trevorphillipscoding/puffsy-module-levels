package main

import (
	"strconv"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// This file changes members' reward roles one at a time, and keeps what went
// wrong for the Reward roles Page.
//
// A document in the "reward-problems" Collection is the last problem with a
// role, keyed by the role's ID:
//   - role, that ID;
//   - giving, whether it couldn't be given, or else taken;
//   - code, the error's Code;
//   - at, when, in Unix milliseconds.

const problemsCollection = "reward-problems"

const (
	// problemsShown is how long the Page shows a problem.
	problemsShown = 7 * 24 * time.Hour
	// refusalStands is how long levels leaves a role alone after Discord
	// refused it for a reason of its own, such as the role being deleted.
	// Each try uses up Budget that other rewards need.
	refusalStands = 10 * time.Minute
)

// changeRole gives a member a role or takes it, and reports whether it
// could. A problem is noted for the Page, until the same change works.
func changeRole(c caller, member, role puffsy.ID, giving bool) bool {
	problems := c.Collection(problemsCollection)
	last, err := problems.Get(role.String())
	if err != nil {
		_ = c.Log("couldn't read a reward role's last problem: " + err.Error())
		last = puffsy.NewDocument(role.String())
	}
	wasGiving, _ := last.Bool("giving")
	same := last.Revision != 0 && wasGiving == giving
	at, _ := last.Int("at")
	if code, _ := last.String("code"); same && code == puffsy.CodeInvalidRequest && c.Now().Sub(time.UnixMilli(at)) < refusalStands {
		return false
	}
	if giving {
		err = c.AddRole(member, role)
	} else {
		err = c.RemoveRole(member, role)
	}
	if err != nil {
		noteProblem(c, role, giving, err)
		return false
	}
	if same {
		if err := problems.Delete(last.ID); err != nil {
			_ = c.Log("couldn't clear a reward role's last problem: " + err.Error())
		}
	}
	return true
}

// noteProblem logs a problem with a role, and keeps it for the Page.
func noteProblem(c caller, role puffsy.ID, giving bool, problem error) {
	what := "take"
	if giving {
		what = "give"
	}
	_ = c.Log("couldn't " + what + " reward role " + role.String() + ": " + problem.Error())
	code := ""
	if e, ok := problem.(*puffsy.Error); ok {
		code = e.Code
	}
	doc := puffsy.NewDocument(role.String())
	doc.SetInt("role", int64(role))
	doc.SetBool("giving", giving)
	doc.SetString("code", code)
	doc.SetInt("at", c.Now().UnixMilli())
	if err := c.Collection(problemsCollection).Put(doc); err != nil {
		_ = c.Log("couldn't note that problem: " + err.Error())
	}
}

// showProblems is what lately went wrong, newest first, or no blocks.
func showProblems(v *puffsy.PageView) ([]puffsy.Block, error) {
	since := v.Now().Add(-problemsShown).UnixMilli()
	docs, err := v.Collection(problemsCollection).Query(puffsy.ByInt("at").AtLeast(since).Descending().Limit(maxRewards))
	if err != nil || len(docs) == 0 {
		return nil, err
	}
	var rows []puffsy.TableRow
	for _, doc := range docs {
		role, _ := doc.Int("role")
		what := "Take"
		if giving, _ := doc.Bool("giving"); giving {
			what = "Give"
		}
		code, _ := doc.String("code")
		at, _ := doc.Int("at")
		rows = append(rows, puffsy.Row(
			puffsy.RoleCell(puffsy.ID(role)),
			puffsy.TextCell(what),
			puffsy.TextCell(why(code)),
			puffsy.TimeCell(time.UnixMilli(at).UTC()),
		))
	}
	return []puffsy.Block{
		puffsy.Heading(2, puffsy.Text("Lately, puffsy couldn't do this")),
		puffsy.Table([]string{"Role", "Couldn't", "Why", "When"}, rows...),
		puffsy.Paragraph(puffsy.Text("levels tries again the next time the member earns XP. Their XP counts either way.")),
	}, nil
}

// why explains an error's Code to a Server Admin.
func why(code string) string {
	switch code {
	case puffsy.CodeMissingPermission:
		return "puffsy lacks the Manage Roles permission, its own role is below this one, or the role belongs to an integration."
	case puffsy.CodeOverBudget:
		return "levels used up its " + strconv.Itoa(roleChanges) + " role changes for the hour."
	case puffsy.CodeBusy, puffsy.CodeUnavailable:
		return "puffsy was too busy just then."
	case puffsy.CodeInvalidRequest:
		return "Discord refused. The role may have been deleted."
	}
	return "Something went wrong."
}
