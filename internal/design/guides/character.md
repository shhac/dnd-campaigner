# Making a character

Work out whether this is a player character or someone the Game Master (GM) plays, asking only if it isn't clear. Read the campaign's `common/`, `gm/overview.md` and `gm/opening.md`, and the existing party.

Ask two or three related questions at a time. Offer choices that fit this campaign rather than generic classes. Follow `names.md` for the name. If the person you're talking to will play in this campaign, don't reveal GM material in your questions.

## Player characters

Settle, in whatever order the conversation goes:

- **Who they are**: concept, people, class, background and what they want
- **What made them**: three to five things that happened to them, how each felt at the time, and what they took from it. Between them, these should leave them wanting something, minding about somebody, and with a way of getting things wrong that will cause trouble at the table. Someone with no reason to say no makes a dull party member.
- **What they hide**, and who they'd hide it from
- **How they talk**: enough that two of their lines couldn't be swapped with another character's
- **Ability scores**: standard array, point buy, or rolling 4d6kh3 six times

Work out the numbers, then write three files in the campaign's `party/{kebab-name}/`. Templates are in `character-templates/`.

| File | Who reads it | From |
|---|---|---|
| `sheet.md` | the character's player, and the GM | `sheet.md` |
| `appearance.md` | everyone | `appearance.md` |
| `gm.md` | the GM only | `gm.md` |

The sheet is all the player ever learns about their character, so write it from inside the character's head. Test each line with "would they say this about themselves?" Things they're wrong about go in as they believe them, and the truth goes in `gm.md`. So do plans for their arc. Don't write a "doesn't know" list in the sheet: naming a secret tells them it exists.

Write what happened to them, and not how they'll react. "When threatened, he attacks" is an order, and whoever plays them will follow it whatever else is going on. "The last time that he waited, somebody died" leaves them to work out what they'd do tonight. Be exact about the past and loose about the present: how it felt then, what they took from it, and only a hint of where they are with it now, so that play can change their mind. A lesson can be the wrong one, or half learnt, and two of them can pull against each other. Keep enough in there to make them object. If there's a thing they'd never do, say what taught them that. Say each thing once.

The game does arithmetic with the sheet, so keep the shape of Ability Scores, Saving Throws, Skills, What Runs Out, What Builds Up and Inner Conflict. Every skill needs its total bonus. Leave out Spellcasting for someone who has none. List everything they can use only so often in What Runs Out, under the name their features give it, because that is all the game counts: spell slots, powers that need a rest, a kit with so many uses. The game carries out healing, and reactions to an attack, by itself, so write those plainly. Give each way of healing its dice, such as "restores 1d6 + 2 hit points". For a reaction, say "reaction", whose attack it answers, and what it does: "reduce the damage by 1d10+2", "impose disadvantage" or "take the number off the attack roll" with the die named. The Shield spell needs only its name. In the attacks table, Damage starts with the dice or the number, such as "1d6+2 piercing". Armor Class starts with the number the character has in what they normally wear. Leave out either of the two tables if it would be empty. Start Currency with coins the game can count, such as "5 gp, 3 sp", or the campaign's own if `campaign.json` names any, or "None". End that with a full stop before you say anything else about it. Proficiency is +2 at levels 1 to 4, +3 at 5 to 8, +4 at 9 to 12, +5 at 13 to 16 and +6 after that. In Inner Conflict, a low roll always means friction, and each row covers 1 to 20 with no gaps. Move the ranges until the odds match the description. The defaults lean towards friction on purpose, because AI players left alone agree too easily. No outcome may be telling a secret or owning up to one, because that's never left to a die.

The game reads Secrets, so keep that shape too. Whether to tell is always the character's own choice, but before anybody hears one, the game stops them, puts What, Why, Above all and Would tell in front of them with the names of who'd hear, and asks what's moving them. So write Why as what it would cost them, not as shyness, and Would tell as something that outweighs it. A friend asking kindly might be enough for something small, and isn't for something that could ruin them. What and Why are needed. Leave the others out if they don't apply. Give each secret its own entry, two to four in all, and leave out anything they'd admit if asked. In Above all and Knows, name people as the table would.

Someone who has read only `common/` and the new sheet should be asked what they suspect is really going on. If they name something the character is meant to discover, fix the file that told them.

## People outside the party

Settle their role, what they want, what they fear, how they speak, and what they know. An NPC has a player of their own, so split them by who may know what. Write `cast/{kebab-name}.md` from `campaign-templates/cast.md`: all that whoever plays them is given, so nothing they don't know. Write `gm/npcs/{kebab-name}.md` from `campaign-templates/npc.md` for the rest. Skip the stat block unless a fight is likely.
