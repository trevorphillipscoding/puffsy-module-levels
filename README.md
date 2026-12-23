# puffsy-module-levels

A puffsy Module that gives your members XP for taking part. Chatting, reacting and talking in voice earn XP, enough XP reaches the next level, levels says so, and it can give a role:

> 🎉 @ada reached **level 5**!

`/levels rank` shows a member's card, and `/levels leaderboard` who has the most XP. On the Dashboard, its [Pages](#pages) show Server Admins the XP earned each day, and let them change a member's XP or level and pick the reward roles.

## Install

A Server Admin runs:

```
/puffsy install github.com/trevorphillipscoding/puffsy-module-levels
```

puffsy asks you to consent to five Capabilities:

- **See messages**, so it hears when a message is sent or a reaction is added. It never asks to read messages, so it can't see what they say;
- **See members**, so the card can show a name and avatar, the leaderboard drops members who leave, and it knows which reward roles a member holds;
- **See voice**, so it can count time in voice. It sees who's in which voice channel and who's muted or deafened, and never hears what's said;
- **Send messages**, so it can announce new levels. Each announcement counts toward its messages Budget, 300 an hour, since everyone reaches the early levels in the first days. Answers to its Command don't;
- **Manage roles**, so it can give and take reward roles. Its role changes Budget is 300 an hour, and swapping one role for another takes two.

The prompt also shows its two Pages, *Leaderboard* and *Reward roles*, and its two Schedules. Every hour at :00 levels checks who's in voice, in case it missed someone coming or going, and every day at 04:00 server time it forgets old daily XP.

Counting starts when you install it. Nothing from before counts, and time in voice may take up to an hour to start for people already there.

### Reward roles need a permission

To give reward roles, puffsy needs two things in Discord. Everything else works without them.

- **The Manage Roles permission.** puffsy's invite doesn't ask for it, so the consent prompt warns you if it's missing, with a link that grants it.
- **A high enough place.** Discord lets a bot give only roles below its own highest one. In *Server Settings → Roles*, drag puffsy's role above every reward role. A role that an integration manages can't be a reward.

## Commands

| Command | What it does |
|---|---|
| `/levels rank [member]` | Shows a card with your avatar, level, XP, rank, how far it is to the next level, your voice minutes today and the next reward role, or someone else's. Ranks past 1,000 show as "1,000+". |
| `/levels leaderboard` | Shows the members with the most XP, 10 at a time, with **Previous** and **Next** buttons. The line of whoever ran it is marked. |

Everyone in the channel sees both.

## Pages

Server Admins find both on the Dashboard, on the Server's Pages tab and on levels' Install page. Nobody else can open them.

### Leaderboard

- **Top members**: the 10 with the most XP, with their level. `/levels leaderboard` shows the rest.
- **XP each day**: a line each for the XP members earned from chat, reactions and voice, over the last 30 days. Days are in the Server Timezone, and time in voice counts on the day its XP arrives. The XP is what members got, so the XP rate is in it.
- **Change a member's XP or level**: adds, removes or sets either. Changing the level puts the member at its start, with just the XP that reaching it takes. Nobody goes below 0 XP, and levels stop at 1,000.

A change from the form announces nothing and isn't in the chart. If you've set reward roles, the member's follows the new level right away. The form can't change bots, or members who have left.

### Reward roles

The Page lists the roles members get for reaching a level, with a form to add one and a button to remove it. There can be up to 25, one role per level and one level per role.

- **Only the highest.** A member holds the highest reward they've reached. Reaching the next one swaps the roles, and losing levels swaps them back.
- **Pick roles you give out no other way.** A reward role is levels' to give and take: a member who has one by hand or from another bot loses it if their level doesn't call for it. levels never touches a role that isn't a reward.
- **Changes catch up.** After you add or remove a reward, each member's roles follow the next time their XP changes. A role that stops being a reward stays with whoever has it.
- **Taken by hand.** If you take a reward from a member, it stays off until they reach another reward, the rewards change, or they leave and come back.
- **Coming back.** Members who leave and return get their reward back.
- **When puffsy can't.** The Page shows which role puffsy couldn't give or take in the last 7 days, and why. The member's XP counts all the same, and levels tries again the next time it changes.

## Settings

Set them with `/puffsy settings module:levels`, or on the Dashboard. A number outside its range counts as the nearest one allowed.

| Setting | What it does | Default |
|---|---|---|
| **Where to announce** | *Where it happened* announces a new level in the channel of the message or reaction that reached it, or in the voice channel's own chat, *One channel* always in the same channel, and *Off* nowhere. | Where it happened |
| **Channel** | The channel for *One channel*. Until you pick one, *One channel* announces nothing. You can leave it unset otherwise, though `/puffsy list` mentions it. | unset |
| **Message** | What an announcement says; see below. | `🎉 {member} reached **level {level}**!` |
| **XP rate** | How much of the usual XP members earn, as a percentage from 0 to 1000. 200 doubles it, and 0 pauses XP. | 100 |
| **Cooldown** | How many seconds pass before the same activity earns a member XP again, from 0 to 3600. | 60 |
| **XP for a reaction received** | What a reaction earns the message's author, from 0 to 100. | 10 |
| **XP for reacting** | What a reaction earns the member who reacts, from 0 to 100. | 3 |
| **XP per voice minute** | What each minute in voice with others earns, from 0 to 100. | 10 |
| **Voice minutes a day** | How many minutes in voice can earn a member XP each day, from 0 to 1440. | 120 |

### The message

| Placeholder | Becomes |
|---|---|
| `{member}` | a mention of the member, which pings them |
| `{name}` | their name in the Server, without a ping |
| `{level}` | the level they reached |
| `{xp}` | all the XP they have |
| `{role}` | the reward role they got with the level, without pinging it; nothing if they got none |

When a member gets a reward and your message has no `{role}`, "They earned @role." is added to the end. Anything else in braces is left as you wrote it. A message that comes out longer than 2,000 characters is cut.

## How levels works

- **Chatting.** A message earns 15 to 25 XP, picked at random, at most once per cooldown. The messages Discord itself posts in a member's name, such as "ada joined the server", a boost or a pinned message, earn nothing.
- **Reacting.** A reaction earns the message's author 10 XP and the member reacting 3. Each has a cooldown of its own, apart from chatting's. Reacting to your own message earns nothing, and an author earns only once they're on the leaderboard, which their first message or reaction does. Taking a reaction off keeps the XP. A reaction to a message Discord posted in a member's name counts as one to a message of theirs: Discord doesn't tell puffsy which it was.
- **Voice.** A minute in voice earns 10 XP, up to 120 minutes a day. For this limit, days are in UTC.
  - It counts while you and at least one other member are in the same channel, neither of you muted or deafened, by yourselves or a moderator. Bots are no company, and the Server's AFK channel never counts.
  - The XP arrives when that stretch ends: you leave, move, mute or deafen, or the last of your company does. Only its whole minutes count. The rank card's voice minutes include the stretch still running.
  - Voice has no cooldown.
  - levels can miss a change, such as while puffsy restarts, so it checks every hour who's in voice. A stretch that turns out to have ended unnoticed earns nothing, since nobody knows when it did, but a change that's only on its way still counts. Nor does one that went unchecked for more than an hour and a half, which means a check was missed, such as while levels was paused.
- **The XP rate** applies to all of it, rounded to the nearest whole XP. An activity that rounds to 0 earns nothing.
- **Levels.** Going from level *n* to the next takes 5*n*² + 50*n* + 100 XP: 100 XP for level 1, 155 more for level 2, 4,675 in all for level 10. The top level is 1,000; XP keeps counting past it.
- **Announcements.** Passing several levels at once makes one announcement. If puffsy can't post one, because the Budget is used up, puffsy is busy, or it may not post in that channel, it's dropped. The level still counts.
- **Bots** and webhooks never earn anything.
- **Members who leave** keep their XP but are off the leaderboard until they come back.
- **While it's paused**, levels counts nothing, and doesn't catch up afterwards.

## What it stores

In your Server's Collections:

- One document per member who has earned XP: their ID, their XP and place on the leaderboard, whether they've left, which reward role levels last gave them, when each activity last earned them XP, the ID of the last message that did, and the last day they earned XP in voice, with how many minutes.
- One document per member in voice, deleted when they leave it: their ID, the channel, whether they're taking part, since when that has counted, and whether the hourly check doubts it still does.
- When it last checked who's in voice, and the AFK channel's ID.
- For each day, the XP the whole Server earned from chat, reactions and voice, with no member in it. Kept for 90 days.
- Your reward roles, and the last problem with each: the role, what went wrong and when, but not whose role it was.

It stores no names, no message text and no history of who was in voice. Members' IDs are declared as such, so puffsy can delete their documents when a member asks to be forgotten.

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
| `voice.go` | Time in voice: who's there, crediting minutes, the daily limit and the hourly check. |
| `voicerules.go` | The rules for which time in voice counts. It knows nothing about levels, so you can copy it with its tests. |
| `days.go` | The XP earned each day: counting it, its chart, and forgetting it. |
| `commands.go` | The rank card and the leaderboard. |
| `leaderboard_page.go` | The Leaderboard Page, and its form. |
| `rewards.go` | The reward roles, and making a member's roles follow their level. |
| `reward_problems.go` | Giving and taking one role, and keeping what went wrong. |
| `rewards_page.go` | The Reward roles Page. |
| `announce.go` | Where and how a new level is announced. It knows nothing about levels, so you can copy it. |
| `levels_test.go`, `leaderboard_page_test.go`, `rewards_test.go`, `voice_test.go` | Tests through `sdktest`. |
| `voicerules_test.go` | Tests of the voice rules alone. |
| `Makefile` | `make release` runs the same steps as the release workflow. |
| `.github/workflows/release.yml` | Builds, attests and publishes a Release when you push a tag. |

### For Authors: what this Module shows

levels is an ordinary Module, with no powers other Modules lack. It's a worked example of:

- **Counting on a busy Server.** Every message is an Event, so most of them cost three small host calls: the Settings, the time, and one document that says the cooldown isn't over.
- **A leaderboard that can't tie.** A query sorts on one field and has no cursor. The indexed `standing` holds the XP and then the member's ID, padded so that text sorts as numbers. No two are alike, so paging can always carry on from the last one. Only members on the leaderboard have the field, so whoever left isn't found.
- **Voice without reading a full channel.** Someone's time in voice depends on who else is there, but only on whether anyone is. An index on the channel of those taking part finds two others, so a change costs about ten small host calls with 3 people in the channel or 300, and each member whose time ends with it a few more.
- **Correcting a picture.** Voice changes can be missed, so an hourly Schedule compares what's stored with `VoiceNow`, in steps of a batch when there's a lot to write. `VoiceNow` can be ahead of a `VoiceChange` that still waits in the Install's queue, so the check only doubts a stretch that seems to have ended, and drops it in a batch step, which waits its turn behind that Event. When puffsy can't tell who's in voice, it leaves everything as it is.
- **Store first, then announce.** The XP is stored before anything reaches Discord, and a failed announcement is logged rather than returned, so a refusal never costs or repeats XP.
- **Daily numbers.** One document a day, counted with `Increment` and keyed by the date in the Server Timezone, so the chart reads 30 documents at most, however busy the Server.
- **A form that changes what Events also change.** The form goes through the same function as everything that earns XP, so roles follow without more code. It checks the member and the amount itself, and answers with a problem the Server Admin can act on.
- **Roles that catch up.** A member's document notes which rewards their roles were last made to follow, and only once every change worked. While that's current, earning XP looks nobody up; when a change failed or the rewards changed, the next change to their XP puts it right.
- **Text members chose.** `{name}` is escaped before it goes in a message, so a name can't format it or ping anyone.
- **State in buttons.** The leaderboard's buttons carry the page and whoever ran the Command in their custom IDs, so nothing has to be stored for them.
