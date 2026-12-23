// Command levels is a puffsy Module that gives members XP for taking part.
// Chatting, reacting and talking in voice earn XP, enough XP reaches the
// next level, and levels announces it. /levels rank shows a member's card
// and /levels leaderboard everyone's standing.
package main

import (
	"math/rand/v2"
	"time"

	"github.com/trevorphillipscoding/puffsy-sdk/puffsy"
)

// A message earns a random amount of XP from chatLeast to chatMost.
const (
	chatLeast = 15
	chatMost  = 25
)

// messages is the Budget of announcements an hour. A Server's first days are
// the busiest, since everyone reaches the early levels.
const messages = 300

// roleChanges is the Budget of reward roles given and taken an hour. Swapping
// one for another takes two.
const roleChanges = 300

// Module is this Module's manifest and handlers. puffsy reads the manifest
// from the built .wasm; the tests load the same value through sdktest.
var Module = &puffsy.Module{
	Command: puffsy.Command{
		Name:        "levels",
		Description: "XP and levels",
		Subcommands: []puffsy.Subcommand{{
			Name:        "rank",
			Description: "Show your level, XP and rank, or someone else's",
			Options: []puffsy.Option{{
				Name:        "member",
				Description: "Whose rank to show (yours if you leave it out)",
				Type:        puffsy.User,
			}},
			Handler: rank,
		}, {
			Name:        "leaderboard",
			Description: "Show who has the most XP",
			Handler:     leaderboard,
		}},
	},
	Capabilities: []puffsy.Capability{puffsy.SeeMessages, puffsy.SeeMembers, puffsy.SeeVoice, puffsy.SendMessages, puffsy.ManageRoles},
	Budgets:      puffsy.Budgets{Messages: messages, RoleChanges: roleChanges},
	Events: puffsy.Events{
		MessageSend: chatted,
		ReactionAdd: reacted,
		MemberJoin:  joined,
		MemberLeave: left,
		VoiceChange: moved,
	},
	Settings: []puffsy.Setting{
		{
			Name:        "announce",
			Label:       "Where to announce",
			Description: "Where to say that a member reached a new level",
			Type:        puffsy.ChoiceSetting,
			Options:     []string{whereItHappened, oneChannel, off},
			Default:     puffsy.DefaultChoice(whereItHappened),
		},
		{
			Name:        "channel",
			Label:       "Channel",
			Description: "The channel to announce in, when you pick One channel",
			Type:        puffsy.ChannelSetting,
		},
		{
			Name:        "message",
			Label:       "Message",
			Description: "You can use {member}, {name}, {level}, {xp} and {role}",
			Type:        puffsy.StringSetting,
			Default:     puffsy.DefaultString("🎉 {member} reached **level {level}**!"),
		},
		{
			Name:        "rate",
			Label:       "XP rate",
			Description: "How much of the usual XP members earn, as a percentage; 0 pauses XP (0 to 1000)",
			Type:        puffsy.IntegerSetting,
			Default:     puffsy.DefaultInteger(100),
		},
		{
			Name:        "cooldown",
			Label:       "Cooldown",
			Description: "Seconds before the same activity earns a member XP again (0 to 3600)",
			Type:        puffsy.IntegerSetting,
			Default:     puffsy.DefaultInteger(60),
		},
		{
			Name:        "reaction-received",
			Label:       "XP for a reaction received",
			Description: "What a reaction earns the message's author (0 to 100)",
			Type:        puffsy.IntegerSetting,
			Default:     puffsy.DefaultInteger(10),
		},
		{
			Name:        "reacting",
			Label:       "XP for reacting",
			Description: "What a reaction earns the member who reacts (0 to 100)",
			Type:        puffsy.IntegerSetting,
			Default:     puffsy.DefaultInteger(3),
		},
		{
			Name:        "voice",
			Label:       "XP per voice minute",
			Description: "What each minute in voice with others earns (0 to 100)",
			Type:        puffsy.IntegerSetting,
			Default:     puffsy.DefaultInteger(10),
		},
		{
			Name:        "voice-minutes",
			Label:       "Voice minutes a day",
			Description: "How many minutes in voice can earn a member XP each day, in UTC (0 to 1440)",
			Type:        puffsy.IntegerSetting,
			Default:     puffsy.DefaultInteger(120),
		},
	},
	Collections: []puffsy.Collection{{
		// One document per member who has earned XP, keyed by the member's
		// ID; xp.go says what's in it.
		Name:         "members",
		Indexes:      []puffsy.Index{{Field: "standing", Type: puffsy.StringField}},
		MemberFields: []string{"member"},
	}, {
		// One document per member in voice; voice.go says what's in it.
		Name: "in_voice",
		Indexes: []puffsy.Index{
			{Field: "member", Type: puffsy.StringField},
			{Field: "active_in", Type: puffsy.StringField},
		},
		MemberFields: []string{"member"},
	}, {
		// One document with all the reward roles; see rewards.go.
		Name: rewardsCollection,
	}, {
		// The last problem with each reward role; see reward_problems.go.
		Name:    problemsCollection,
		Indexes: []puffsy.Index{{Field: "at", Type: puffsy.IntField}},
	}, {
		// The XP earned each day; see days.go.
		Name:    daysCollection,
		Indexes: []puffsy.Index{{Field: "day", Type: puffsy.IntField}},
	}},
	Schedules: []puffsy.Schedule{
		{Name: "voice", When: puffsy.Hourly(0), Handler: correctVoice},
		{Name: "clear-up", When: puffsy.Daily(puffsy.At(4, 0)), Handler: clearUp},
	},
	Pages: []puffsy.Page{
		{Name: "leaderboard", Title: "Leaderboard", Handler: showLeaderboard, Submit: changeMember},
		{Name: "rewards", Title: "Reward roles", Handler: showRewards, Submit: changeRewards},
	},
	OnComponent: turnPage,
	OnBatch:     goOn,
}

// caller is what levels needs of any handler.
type caller interface {
	announcer
	Settings() (*puffsy.Settings, error)
	Collection(name string) *puffsy.Documents
	Now() time.Time
	ServerTimezone() (string, error)
	AddRole(member, role puffsy.ID) error
	RemoveRole(member, role puffsy.ID) error
}

// settings are the Settings, each number held to its range.
type settings struct {
	*puffsy.Settings
	rate     int64 // a percentage
	cooldown int64 // in seconds
	received int64 // XP for a reaction received
	reacting int64 // XP for reacting
	voice    int64 // XP per voice minute
	// voiceMinutes is how many minutes a day in voice earn XP.
	voiceMinutes int64
}

func readSettings(c caller) (settings, error) {
	s, err := c.Settings()
	if err != nil {
		return settings{}, err
	}
	return settings{
		Settings: s,
		rate:     clamped(s, "rate", 0, 1000),
		cooldown: clamped(s, "cooldown", 0, 3600),
		received: clamped(s, "reaction-received", 0, 100),
		reacting: clamped(s, "reacting", 0, 100),
		voice:    clamped(s, "voice", 0, 100),

		voiceMinutes: clamped(s, "voice-minutes", 0, 1440),
	}, nil
}

// chatted gives a message's author XP. Discord's own system messages, such
// as the one when a member joins, come in a member's name, but the member
// didn't write them.
func chatted(e *puffsy.Event, m *puffsy.MessageSend) error {
	if m.Bot || m.Webhook || m.System {
		return nil
	}
	s, err := readSettings(e)
	if err != nil {
		return err
	}
	return earn(e, s, gain{
		member:   m.AuthorID,
		username: m.Username,
		by:       chatting,
		xp:       chatLeast + rand.Int64N(chatMost-chatLeast+1),
		message:  m.MessageID,
		where:    m.ChannelID,
	})
}

// reacted gives XP to the author of the message reacted to, and to whoever
// reacted. Nobody earns anything from their own reaction to their own
// message.
func reacted(e *puffsy.Event, r *puffsy.ReactionAdd) error {
	if r.Bot || r.MemberID == r.MessageAuthorID {
		return nil
	}
	s, err := readSettings(e)
	if err != nil {
		return err
	}
	if r.MessageAuthorID != 0 {
		err = earn(e, s, gain{member: r.MessageAuthorID, by: beingReactedTo, xp: s.received, where: r.ChannelID})
	}
	// One member's failure doesn't cost the other their XP.
	if err2 := earn(e, s, gain{member: r.MemberID, username: r.Username, by: reacting, xp: s.reacting, where: r.ChannelID}); err == nil {
		err = err2
	}
	return err
}

// joined puts a member who came back on the leaderboard again, and gives
// them their reward role back.
func joined(e *puffsy.Event, j *puffsy.MemberJoin) error {
	if err := setGone(e, j.MemberID, false); err != nil {
		return err
	}
	return giveBack(e, j.MemberID)
}

// left takes a member who left off the leaderboard. Their XP is kept.
func left(e *puffsy.Event, l *puffsy.MemberLeave) error { return setGone(e, l.MemberID, true) }

func init() { puffsy.Register(Module) }

// main is never called: puffsy runs the Module through its exports.
func main() {}
