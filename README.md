# D&D Campaigner

Play a D&D campaign where the Game Master and the rest of the party are AIs, and nobody at the table knows what they shouldn't.

**Being rebuilt.** You can play today, as one of the characters or watching an all-AI party, in your browser, on your phone or in the terminal. Turning a game into a book comes next. The earlier system, which ran on Claude Code Teams, is under `archive/2026-h1/` and in its original layout at the tag `2026-H1-system`.

## Play

You need Go and a signed-in [Claude Code](https://claude.com/claude-code). Playing counts towards your Claude usage.

```
go build -o bin/campaigner ./cmd/campaigner   # again after each update

bin/campaigner serve                          # then open the address it prints
```

That opens on a menu. **Continue** goes back to the game you played last, at the line you'd read up to, and **Campaigns** shows all seven, each with its own screen, its party and your saved games. [campaigns/](campaigns/README.md) says what each is about.

The AIs play everyone, unless you [play a character yourself](#playing-a-character) or nudge one, which you can do in the browser at any point. A scene is 15 to 40 minutes of reading, and a session is four of them unless you say otherwise. You can stop anywhere, or try `--beats 1` first.

### The menu

Each saved game shows where you left it, whose eyes you had, and the last thing you were told, never anything you haven't read. Open **More** under one to:

- **change the settings** before you go on: how many scenes the next session has, which act the story has got to, whether to fade to black, whether to draw new pictures or new outfits, and which AI plays whom.
- **go back to the end of an earlier session**, and play on from there differently. That makes a copy, so the game you had is still there.
- **put it away**, if you're done with it. It goes to the bottom of the campaign's screen, and you can bring it back. Nothing on the page deletes a game.

While you play, **Save and leave** is under the cog. When a session is over you can start the next one or go back to the menu. One game is on at a time, and it uses nothing while you're away from it. **Ctrl-C** in the terminal stops everything at any moment, and that's saved too.

### In your browser

A new game starts by asking how you want to play: watch everyone, or be one of the characters there at the start. You can change it whenever you like. Some campaigns open with a short scene that only one character was there for. You're shown it if you're watching or playing them, and it's left out if you're somebody else, who wouldn't know.

Each session after the first opens with a short **Previously**: a few pages of what happened last time and where things stand, made from only what you saw of it. **Skip** goes straight to the game.

The game waits for you: while you read one turn, the next is being prepared, and nothing goes further until you get there. Closing the page holds the game too.

| To | Do |
|---|---|
| pause, or go on | space, or ⏸ and ▶ in the middle |
| go back or forward | the arrow keys, or the arrows either side. Pressing the words goes forward too |
| change how long each line stays | the cog in the top corner: slow, normal or fast, or wait until you go on yourself, or let the game run on without you |
| turn the sound off, or change its volume | M, or the cog |
| turn off only the music, or change its volume | the cog |
| see only what one character knows | press them, then **See through their eyes**. Their name at the top, with an ×, takes you back |
| see journals, private rolls and choices, and the Game Master's notes | the cog, then **Everybody's secrets**. **Spoilers** |
| read a character's sheet | press them, then **Character sheet** |
| reread or jump back | the open book |
| look somebody up | the open book, then **People**, or press them on the stage: who they are, how they seem, what you've promised each other and what you still wonder about them |

Three dots over someone's head mean they're thinking. When somebody tries something that might fail, a badge under their words names the skill, and whoever throws the dice is shown throwing them, with what they need, how close they came and what comes of it. Everybody who saw them try sees that too, unless it was a lie, because they may have believed it. When knowing how it went would give something away, as with a Perception check that misses, it says "???", and it comes out in the story. A character who is somewhere else has only a small card on the right, with "???" for how they're doing.

When somebody answers a line that others have talked over, their speech bubble quotes it.

The bar under each character is how many hit points they have left. The numbers are for whoever plays them and anyone watching the whole table; everybody else sees that they're hurt. Someone with none left is out cold: they see and hear nothing but what is for them alone, such as a dream, and the table rolls their death saves until they're helped, recover or die. People can also have conditions, such as poisoned, or anything the Game Master makes up, which can last until something ends them, for some turns, or for so long by the clock. One can also make somebody better at a skill for as long as it lasts, and the dice count that. A `+5` after somebody's hit points is five more lent to them, which go first. Press a character and open their sheet to see what each one means and how long it lasts.

The table also counts what people eat and drink, by the clock. Somebody who has just eaten is told that they're full, and anybody who goes on past that is overfull and feels it for a while. Nobody is stopped. Go too long without and you're hungry or thirsty, which only you are told; go a day without and it's harder to do anything. Strong drink makes people tipsy, then drunk, then legless, which everybody can see, and it wears off by the hour. How much it takes depends on their Constitution. If you play somebody, just write what they have: it's counted from your words, and nobody stops you.

Dice, speech, whispers, comings and goings and the end of a scene each have a sound. Quiet music plays under it all, made up as it goes: each campaign has its own key, pace and instruments, and it grows tense, sad or cheerful with the last few things people said and did. Your browser may keep them off until you've clicked somewhere on the page.

Every campaign here has pictures: faces change with how people feel, and the Game Master chooses the place shown behind them, by day or by night. Anybody can put on whatever they like, and whoever wasn't there finds out when they next meet. The picture changes if they've been drawn in those clothes, such as something to sleep in, and otherwise stays as it was. Some also have extras: pictures of people who are nobody in particular, for whoever the Game Master makes up as you play. One face is never two people in the same game.

Rain and snow fall on whoever is out in them, in front of people as well as behind. The Game Master says what the sky is doing, and the table works out who gets wet. They stay wet for a while after they come in, and snow melts off them, and whoever they're with can see it. From indoors you hear it through the roof. You can turn all of this off behind the cog, and it keeps still if your device asks for less movement.

With `--draw`, someone no picture suits is drawn while you play. Until that's done, which takes a few minutes, they're a plain shape. Somewhere no picture shows is drawn too, usually within a minute, and again by night if you're there after dark. It needs the [Codex](https://developers.openai.com/codex/cli) command signed in to ChatGPT, makes nine pictures for each person, and draws at most six people and eight places a session. Codex is told what a stranger would see and nothing else about the game. The pictures stay on your computer, without names, and are used again when somebody or somewhere like that turns up in another game:

```
bin/campaigner extras the-rot-beneath                   # who and where has been drawn, and where to look at them
bin/campaigner extras keep the-rot-beneath 1766530000   # move one into the campaign's folder, to commit
```

When somebody puts on something they don't own, and there's already a picture of them in clothes like it, they're shown in that a few seconds later. With `--draw-outfits`, or **Draw new outfits** in the menu, somebody no picture suits is drawn in what they've put on, a few minutes later. It's off unless you ask for it: each outfit takes nine pictures, and there are three outfits in a session at most. They belong to that game alone, unless you put one in the campaign: see `campaigns/README.md`.

The biggest moments get a picture of their own: somebody owns up, is taken away, is lost or is saved. There are two in a session at most. The Game Master picks them, play carries on while they're drawn, and only those who saw the moment see the picture. If it's ready when you get there it follows the words, and a tap puts it away. If it isn't, the next pause offers it. Either way it's beside those words in the story so far. These pictures are kept with the game and never with the extras.

### When the party splits up

Play is in one place at a time, and moves between them by itself. If you're watching everyone, a small button under the name of the place says that there are others elsewhere. Press it to see where, and who is there, then pick a place to go to. Play goes there once whatever is going on has been settled, and stays with those people, wherever they walk to, until you choose somewhere else, press **Let the story choose**, or the scene ends. Nothing happens to anybody else while you're away, so you miss nothing. A person playing a character elsewhere still gets their turns. While you play a character, or look through one's eyes, you see only where they are.

### Playing a character

Choose somebody when the game starts, or change your mind later: the cog, then **How you're playing**, or the menu that opens when you press a character. It needs a game being played with `--web`.

| To | Do |
|---|---|
| take a character over | **Play as** them. If they're in the middle of a turn and haven't said or done anything yet, it becomes yours |
| hand them back | **Hand them back**. An AI carries on from there, knowing what the character knows |
| have a word with whoever an AI is playing | **Nudge them**, with a sentence such as "be blunter with her". Their turn comes sooner, and they do it when it fits what's happening, in their own way, or let it go if the chance has passed. Nobody else at the table hears it. Until they do, the same menu has **Change the nudge**, which opens it with your words still there, and **Take back the nudge**. There is only ever one waiting for each character |
| speak before your turn comes | the raised hand, beside the arrows, then **Speak next**, while you're playing somebody. The scene can't close, and no time can go by, until you've had your turn. When somebody says your character's name, **Cut in?** pops up over it. Nothing waits for you to answer, so you can go on listening |
| ask about the game itself, such as why something did or didn't happen | the raised hand, then **Ask the Game Master**. The story waits, and nobody in it hears. The answer comes from only what you've read so far, so it can't spoil anything. If you have a point, the Game Master looks at it on their next turn, puts it right if they agree, and tells you |

When your turn comes, a panel opens once you've read what led up to it:

- **Say** something aloud, or quietly to people you pick, or sing it. Something small that you do in the middle of it goes between asterisks: *My father. \*He looks at the clock.\* Never mind.* Whoever can't see you hears only that you stopped. If you can be heard next door, you can also **Shout it**. **A promise** has the table remember your words, all of them or some, and remind whoever heard until it's kept, broken or let go. When the last words to you were quiet ones, it starts out quiet, to whoever said them, and **Aloud** changes that.
- **Go** anywhere. The places close by are listed, and you're there at once. If you know the way to somewhere further, you keep walking until you get there or come across somebody. You can hurry past them, if you go on again straight away. For **Somewhere else…**, write where: the Game Master says how the journey goes, which ends your turn. You can ask people along, and each decides for themselves. Only the people where you are can hear you, so go to somebody before you speak to them. Everyone you leave and everyone you come to sees you, unless you slip away or arrive unnoticed.
- **Do** something, openly or unnoticed. If it's to learn something, such as going through a drawer, put what under **To find out…**: only the Game Master sees it, and has to tell you what you find, even if it's nothing. If it makes something you could keep or hand over, such as a painted sign, say what under **Makes…**, and it's yours. After two turns of doing things unnoticed, or three for somebody stealthy, more of it takes a roll against whoever there is the most watchful, and if that goes badly everybody sees it. You're warned first. It stops taking a roll after a few turns, or sooner with a new scene, a new place, somebody joining you or a fight.
- **Take**, under **More**, whatever is lying about, such as money you've been told of, or what somebody is holding out to you. If they've offered it in words, say so with **They've offered it**. If they aren't offering it, that takes a roll. **Give** has **Hold it out**, for them to take or leave.
- **Ready**, under **More**, to do something the moment something else happens, such as slamming the door if anybody comes near it. You go as soon as it does, before anybody else, and you can still change your mind. Only you and the Game Master know.
- **Wait**, under **More**, to rest, sleep or let time go by. The Game Master has to answer that too.
- **Try** something that might fail, and which skill, or which of your attacks, you're trying it with. The Game Master decides how hard it is, and the dice decide the rest, so this ends your turn, and it's settled before anybody else goes. If you've something to say as you do it, say it first. Everybody there is given your words, so if it's a trick, put what it's for under **What for?**, which only the Game Master sees.
- **Torn**: roll for one of your character's own conflicts, when you'd rather they decided for themselves.
- **Recall**, under **More**: ask yourself about anything your character has seen or heard, however long ago, and you're told how often it happened and when. Once a turn.
- **Secret**, under **More**: note something you've come to know or done, with why you're keeping it. Only you and the Game Master know, and it stays in your story so far.
- **Wear**: put on other clothes, whether your character has them or gets hold of them somehow. Say who they'd pass for if it's a disguise, and that's who they are to anybody who doesn't see them change: another person, whom nobody connects with your character. **Say who you are**, with something you say, ends that for whoever hears, and the Game Master can have somebody see through it.

Some things run out: spell slots, powers that need a rest, a healer's kit. When you **Do** or **Try** something, **Use up…** says what it takes and how many you have left, and you can't use what's gone. If you can heal people, **Heal with** asks who it's for, and the table gives them their hit points. Your sheet lists it all under **What's left**. When the party stops to rest, the table gives back whatever that much rest restores, and spends hit dice to mend anyone who's hurt. The numbers are for you, the Game Master and anyone watching with secrets shown.

When something is about to hit you, or a friend you can see, and there's something you could do about it, the story stops and asks you, though it isn't your turn. Your character may have a way to turn it aside or soften it, and anybody can **Step in the way** of a blow meant for a friend, which then goes for them instead. Pick what to do and say how, if you like, or **Let it land**. You're only asked when it could make a difference, and once you've done something like this you can't again until your next turn has begun. AI players are asked too, though not whether to step in the way at every blow: only once their friend looks hurt, or if they had something else they could do.

When you attack somebody, the table counts what they have left, and doesn't tell you. You see when they're hurt, when they're barely standing and when they go down.

The table also keeps everybody's money, and remembers who has anything worth remembering. **Give** hands something over, pays for it or leaves it behind, and you can do that unnoticed. The Game Master says when you find, buy or lose something. Whoever is robbed without noticing goes on thinking they have it, until they reach for it. Your sheet shows what you have under **Belongings**.

It remembers promises as well, in the words they were made in, and reminds everyone who heard until they're kept, broken or let go. **People**, in the open book, has them beside whoever they're with, and pressing one shows where it was said. What you see there is only what your character knows. Your own belongings are on your character sheet, with a button at the top that takes you to them.

If somebody in the party has just been asked something when a session runs out, they get to answer, and the Game Master has the last word. A Game Master who wants to stop on the question can, and then the next session starts with it.

As a session ends, before you write in your journal, a page called **What you changed** looks back at up to three things you chose and what came of each. It's put together from only what your character saw, it says nothing of what might have been, and there's no page if nothing came of anything. The arrows go back to where it happened, and the page stays in the open book. If you're watching, it's about the whole party.

Characters grow. When the party has come through something that will stay with them, well or badly, the Game Master can say so as a session ends, and everybody goes up a level. That's once every other session at most, and it isn't for keeping score: nobody counts kills or points. The program works out the numbers, a model that knows the rules says what each class gets, and where there's a choice you pick from two or three ways, on your own page, with what each would change. Everyone else picks for themselves, by what they've been through. The new sheet is there from then on.

Everybody keeps notes on the people they've had to do with, in their own words: what somebody is to them, how they feel, and what's unsettled. Nobody else in the story sees them, so two people's notes on each other needn't agree. The table asks for them when a scene ends, before somebody goes off, and when somebody else has gone, and shows them again when those two next meet. People outside the party do the same, and remember it if they come back. The table also keeps count of what happens between people, so that a second kiss isn't treated like a first, and everybody's count is only of what they saw. For anything else, a character can think back over all they've seen and heard and be told how often it happened. **People** in the open book shows your character's notes on somebody, and what's been counted.

What they learn comes from their journals. With each one they can put down one thing that the day taught them, right or wrong. They're reminded of it as they play, and yours are on your character sheet.

The table keeps the time of day too. The hour is beside the name of the place, and touching it shows what you're trying to do, what the place is like and what you know to be coming, and by when. The clock creeps on by itself while people talk, though not in a fight, and scenes, journeys and rests move it further. The Game Master is told when something falls due, and nobody can sleep a night through twice in one day. The Game Master can't move your character on without your say, unless they're carried off, and a scene doesn't close while you still have something unfinished in it. Before a long time goes by, the Game Master is made to ask you what you do, unless you've only just had a turn.

It keeps what each place is like as well. Nobody has a turn somewhere until the Game Master has described it, and everyone there is told the same, whoever comes later included, along with who's with them and where they could walk to. What only some of them know about a place, such as a loose board, is told to them alone. When somebody shuts the shutters or puts out the lamp, that's kept too, and whoever comes in later finds it so. If they did it unnoticed, only they and the Game Master know.

And it sees that nobody loses the thread. Nobody has a turn beside someone until they've been told who that is and why they're there, as far as anyone can tell, which is shown with the first thing that person says or does, and again when you press them. In every scene the Game Master also has to say what the party is trying to do and what's lost if they don't. That comes up as the scene opens, and the name of the place shows it at any time, with how things stood when the story began if you're watching everyone. Your character is told only their own.

When people are in different places, the story stays with some of them for a while before it moves on, and what the Game Master tells the others waits until then. When people meet again after being apart, each is reminded that the other hasn't heard what they have, and whether to say is up to them. A second model reads what the Game Master is about to tell anyone, and points out what they couldn't know. Before play passes to the party, it also compares what has just happened with what everybody goes by: what the place is like, who's there, the ways out and the time. If the shutters have been thrown open and are still down as closed, the Game Master puts that right first. Everybody, the Game Master included, is told when they've worn out a phrase. Some campaigns also list a few facts that nobody could follow the story without, and the Game Master is asked for each one until it's been said.

If your character has a condition, you can try to make use of it, and the Game Master says whether that's allowed.

Otherwise do as many as you like in one turn, then press **I'm done**. If you haven't done anything, or haven't sent what you've written, it asks once before your turn goes by. The arrow in the corner puts the panel away while you reread something. You have as long as you want, and the game waits. It has the same rules for you as for an AI, and tells you when something isn't allowed.

You see only what your character sees while you play, and their sheet shows you everything they know, including what they'd rather keep to themselves. It opens by itself the first time you play somebody, with who they are at the top, and the story waits while you read it. If you've been watching everyone, you'll know more than they do. At the end of the session you can write their journal, or leave it.

You can play more than one character, each in a browser tab of their own, and somebody else can play from another device.

### On your phone

With `--tailscale`, the game is also at an address that your other devices can open from anywhere, over your private [Tailscale](https://tailscale.com) network. It is never on the public internet.

```
bin/campaigner serve --tailscale
```

This computer needs Tailscale running, with [HTTPS turned on](https://tailscale.com/kb/1153/enabling-https) for your network, and it has to stay awake. On a Mac, put `caffeinate -i` in front of the command.

Devices signed in to Tailscale as you go straight in. Anybody else on your network needs the PIN printed when the game starts, which is new each time. They can join whichever game is on, but the menu and your saved games are only for you. The address stays the same, so it's worth a bookmark. If something else uses port 8443, choose another with `--tailscale-port`.

`play`, `continue` and `show` take `--tailscale` too.

### In the terminal

You can skip the menu:

```
bin/campaigner play the-ember-tithe                     # start a game, and print it here
bin/campaigner play the-ember-tithe --web               # start one in your browser instead
bin/campaigner games                                    # list saved games, newest first
bin/campaigner continue                                 # the next session of the game you played last
bin/campaigner continue the-ember-tithe-2026-12-23-2    # or of the one you name
```

`play` takes a campaign's folder name.

Each block says who it came from and who noticed. Speech is in quotes and actions are in italics. Each party member has a colour, and everyone outside the party shares another.

In the browser, a name always looks like what it names: people are bold, the party in their own colours, while places are tinted green and skills violet. A name is marked only once you'd know what it is, so a mark never gives anything away.

```
the innkeeper → everyone
  “We're shut.”

Lasinne → Ossara · quietly
  “She's afraid.”

Verdakho → nobody else
  Verdakho tries the back door.
  ⚄ stealth: 1d20+5 rolled [9], total 14
```

To read a game back, which uses no model:

```
bin/campaigner show --web            # in your browser, from the beginning
bin/campaigner show                  # the newest game, or name one
bin/campaigner show --as Lasinne     # only what Lasinne knows, journal included
bin/campaigner show --reveal         # everything, secrets too
```

Colour is left out when the output goes to a file, or when `NO_COLOR` is set.

### Settings

Give these to `play` or `continue`. All but `--web` and `--reveal` are saved with the game until you change them.

| Flag | Does |
|---|---|
| `--web` | shows the game in your browser instead of the terminal |
| `--draw` | has people and places the Game Master makes up drawn, when no picture suits them, and the biggest moments. Only in the browser |
| `--draw-outfits` | has people drawn in clothes they haven't been drawn in, when they put some on. Only in the browser |
| `--beats 4` | how many scenes to play this session |
| `--fade-to-black=false` | stops cutting away from intimate scenes. On by default |
| `--act 2` | lets the Game Master read the campaign's secrets up to that act. Starts at 1, and only you can raise it |
| `--debrief` | once the session ends, asks every model that played what was hard and what it would change, for improving the game. Their answers go in `debrief.md` beside the saved game. **Spoilers** |
| `--gm`, `--players`, `--npcs` | which model plays the Game Master, the party, and everyone else. `claude:opus`, `claude:opus` and `claude:sonnet` unless you say |
| `--names` | in the browser, which model tells people from places when somebody says a name that the campaign doesn't explain. `claude:haiku` unless you say; `none` turns it off. It is given only the words the name was said in, and play never waits for it |
| `--reader` | which model reads what the Game Master is about to tell people, for things they couldn't know, and what has happened, for anything on record that's no longer true. It also says whether somebody has already been drawn in clothes like those they've put on, writes what each session opens with and what it says you changed, and says what each class gets with a new level. `claude:sonnet` unless you say. With `none` there's none of that, and a new level brings only what the rules give everybody. It adds a few seconds to some of the Game Master's turns |
| `--model Lasinne=claude:sonnet` | a different model for one person, in the party or with a page in `cast/`. Repeat it for more |
| `--reveal` | also shows journals, private rolls and choices, and the Game Master's notes. In the browser, it starts with everybody's secrets on. **Spoilers** |

Games are saved outside this folder, in `~/.local/state/app.paulie.dnd-campaigner/games/`.

## Make a campaign or a character

```
bin/campaigner new campaign the-last-ferry "three strangers miss the last boat"
bin/campaigner new character the-last-ferry
bin/campaigner check                     # look for mistakes in every campaign
bin/campaigner play the-last-ferry
```

Each `new` is a conversation with a designer that asks, proposes, then writes the files. Then everyone new who will be played gets a fresh reader, given only what their player would be, to look for spoilers. Nothing reaches `campaigns/` until the files pass the checks and you say yes. If you leave early, the same command picks up the draft.

[campaigns/](campaigns/README.md) has the campaigns, and explains how they're laid out. Mind the spoilers.

## How secrets stay secret

A Go program runs the table. It holds the story so far, rolls the dice, keeps count of hit points, conditions, money, belongings, the time, what people have eaten and drunk and whatever runs out, decides whose turn it is (whoever is spoken to answers next, until two people have gone back and forth long enough for somebody else or the Game Master to come in, and the Game Master is asked to wait before moving on if somebody has been asked something and not yet answered, or still has a turn coming; otherwise it rolls for who goes first, and when the party is apart it stays with one place for a few turns before it cuts to another, and goes back to anybody who has waited too long, sooner if a person plays them), and gives each character a sealed AI session of their own. People outside the party get one too, whenever the Game Master brings them in, so an innkeeper can only give away what the innkeeper knows. When somebody tries to persuade, frighten or fool them, the table tells them whether it worked before they answer. When somebody attacks one of the party, the table rolls it against their armour, asks whoever could do something about it, and takes the hit points. It counts what their enemies have left the same way, which only the Game Master is told. Only one of them plays at a time, and each has heard whatever came before, so nobody talks over anybody. A character's session is given the character's own sheet, what everyone knows, and what the character has witnessed. It has no other way to look anything up, so secrets, motives and journals stay private because nothing else can reach them, not because a prompt asked nicely.

The Game Master sees every sheet and page, but never a character's journal or notes on people, or a private roll or choice. They do see what people outside the party write, since they bring those people in and out.

Characters guard what they know from each other, too. Each secret on a sheet says how they learnt it, why they keep it, who above all mustn't know and what might bring it out. Asked about one, they'll usually deny it, dodge or lie. Telling is their own choice, but before anybody hears it the table stops them, shows them what they stand to lose and who'd hear, and asks what's moving them. If they've said that already, they're stopped only when it would reach the very person they keep it from. For people outside the party a private roll decides instead, unless the party has won them over. The Game Master can suggest that now is when they might tell something, and they still decide whether to. The table remembers who has been told. If you play the character, or nudge them into telling, nothing stops you.

- `go test ./...` plays a game with a secret planted in every private place, and fails if one reaches the wrong session, or the page of someone looking through the wrong eyes.
- `bin/campaigner doctor` checks that real sessions on your machine get only the game's tools. Claude Code also tells each session your account's email address, which can't be turned off, so the game refuses anything a model says with that address in it, and `doctor` warns you if it can't find the address to look for. You can still play without it.

## The plan

1. **The table**: an all-AI session, in the browser or the terminal. *Works now*
2. **Your seat**: play a character yourself, in the browser or on your phone. *Works now*
3. **LitRPG**: turn a played game, with its real rolls, into chapters. *Next*
4. **Audiobook**: turn the chapters into audio
