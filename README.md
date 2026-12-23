# puffsy-module-levels

A puffsy Module that gives your members XP for taking part. Chatting and reacting earn XP, enough XP reaches the next level, and levels says so:

> 🎉 @ada reached **level 5**!

`/levels rank` shows a member's card, and `/levels leaderboard` who has the most XP.

## Install

A Server Admin runs:

```
/puffsy install github.com/trevorphillipscoding/puffsy-module-levels
```

puffsy asks you to consent to three Capabilities:

- **See messages**, so it hears when a message is sent or a reaction is added. It never asks to read messages, so it can't see what they say;
- **See members**, so the card can show a name and avatar, and the leaderboard drops members who leave;
- **Send messages**, so it can announce new levels. Each announcement counts toward its messages Budget, 120 an hour.

## Commands

| Command | What it does |
|---|---|
| `/levels rank [member]` | Shows a card with your avatar, level, XP, rank and how far it is to the next level, or someone else's. Ranks past 1,000 show as "1,000+". |
| `/levels leaderboard` | Shows the members with the most XP, 10 at a time, with **Previous** and **Next** buttons. The line of whoever ran it is marked. |

Everyone in the channel sees both.

## Settings

Set them with `/puffsy settings levels`, or on the Dashboard. A number outside its range counts as the nearest one allowed.

| Setting | What it does | Default |
|---|---|---|
| **Where to announce** | *Where it happened* announces a new level in the channel of the message or reaction that reached it, *One channel* always in the same channel, and *Off* nowhere. | Where it happened |
| **Channel** | The channel for *One channel*. Until you pick one, *One channel* announces nothing. You can leave it unset otherwise, though `/puffsy list` mentions it. | unset |
| **Message** | What an announcement says; see below. | `🎉 {member} reached **level {level}**!` |
| **XP rate** | How much of the usual XP members earn, as a percentage from 0 to 1000. 200 doubles it, and 0 pauses XP. | 100 |
| **Cooldown** | How many seconds pass before the same activity earns a member XP again, from 0 to 3600. | 60 |
| **XP for a reaction received** | What a reaction earns the message's author, from 0 to 100. | 10 |
| **XP for reacting** | What a reaction earns the member who reacts, from 0 to 100. | 3 |

### The message

| Placeholder | Becomes |
|---|---|
| `{member}` | a mention of the member, which pings them |
| `{name}` | their name in the Server, without a ping |
| `{level}` | the level they reached |
| `{xp}` | all the XP they have |
| `{role}` | nothing for now; it's kept for reward roles |

Anything else in braces is left as you wrote it. A message that comes out longer than 2,000 characters is cut.

## How levels works

- **Chatting.** A message earns 15 to 25 XP, picked at random, at most once per cooldown.
- **Reacting.** A reaction earns the message's author 10 XP and the member reacting 3. Each has a cooldown of its own, apart from chatting's. Reacting to your own message earns nothing, and an author earns only once they're on the leaderboard, which their first message or reaction does. Taking a reaction off keeps the XP.
- **The XP rate** applies to all of it, rounded to the nearest whole XP. An activity that rounds to 0 earns nothing.
- **Levels.** Going from level *n* to the next takes 5*n*² + 50*n* + 100 XP: 100 XP for level 1, 155 more for level 2, 4,675 in all for level 10. The top level is 1,000; XP keeps counting past it.
- **Announcements.** Passing several levels at once makes one announcement. If puffsy can't post one, because the Budget is used up, puffsy is busy, or it may not post in that channel, it's dropped. The level still counts.
- **Bots** and webhooks never earn anything.
- **Members who leave** keep their XP but are off the leaderboard until they come back.
- **From the install on.** Nothing from before levels was installed counts.

## What it stores

One document per member who has earned XP, in your Server's Collections: their ID, their XP and place on the leaderboard, whether they've left, when each activity last earned them XP, and the ID of the last message that did. It stores no names and no message text. The member's ID is declared as one, so puffsy can delete the document when a member asks to be forgotten.

## Develop

You need Go 1.26 and TinyGo 0.45.

```sh
go test ./...   # the tests drive the Module through sdktest, the SDK's fake puffsy
make release    # test, build module.wasm with TinyGo, and check its manifest
```

Pushing a `v*` tag runs the release workflow, which does the same, attests the build and publishes a GitHub Release with `module.wasm` attached.

| File | Purpose |
|---|---|
| `levels.go` | The manifest, the Settings, and the Event handlers. |
| `xp.go` | The XP curve, earning and storing XP, what follows from a new level, and the leaderboard's order. |
| `commands.go` | The rank card and the leaderboard. |
| `announce.go` | Where and how a new level is announced. It knows nothing about levels, so you can copy it. |
| `levels_test.go` | Tests through `sdktest`. |
| `Makefile` | `make release` runs the same steps as the release workflow. |
| `.github/workflows/release.yml` | Builds, attests and publishes a Release when you push a tag. |

### For Authors: what this Module shows

levels is an ordinary Module, with no powers other Modules lack. It's a worked example of:

- **Counting on a busy Server.** Every message is an Event, so most of them cost three small host calls: the Settings, the time, and one document that says the cooldown isn't over.
- **A leaderboard that can't tie.** A query sorts on one field and has no cursor. The indexed `standing` holds the XP and then the member's ID, padded so that text sorts as numbers. No two are alike, so paging can always carry on from the last one. Only members on the leaderboard have the field, so whoever left isn't found.
- **Store first, then announce.** The XP is stored before anything reaches Discord, and a failed announcement is logged rather than returned, so a refusal never costs or repeats XP.
- **Text members chose.** `{name}` is escaped before it goes in a message, so a name can't format it or ping anyone.
- **State in buttons.** The leaderboard's buttons carry the page and whoever ran the Command in their custom IDs, so nothing has to be stored for them.
