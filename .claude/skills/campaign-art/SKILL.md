---
name: campaign-art
description: Draw or redraw a campaign's people, outfits and places, and check the results. Use when a campaign needs pictures, someone's picture is wrong, or a character needs another outfit.
argument-hint: "[campaign] [who or where]"
---

`campaigns/README.md` says where pictures go and what each file holds. Match a finished campaign's `.json` files, and copy the style from this campaign's `art/style.txt`, or `art/places.txt` for a place. Never use another campaign's pictures.

## People

- **Start from who they are.** Read their page, then pick clothes from where they've been and what they're like inside. Say what each person wears before drawing anybody, and look at the list as a whole: no two alike in cut, outline or main colour, and all of them recognisable when tiny.
- **Outfits differ by kind of garment.** List twenty or more kinds, then choose by personality; never vary one garment between people. Nightwear has fewer layers than day clothes. Give people only what they'd own.
- **Women read clearly as women and men as men**, unless their page says they're androgynous. Everybody is clearly the age their page says. Nothing sexual.
- **Give nothing away.** Draw what a stranger would see. No marks, props or scars that aren't in `appearance.md` or "What people see", and nothing that hints at a secret.

## Drawing

1. Draw one neutral picture, full length, and keep it untouched as `reference.webp`.
2. Get it right before going on. Every other mood, light and outfit is made from it, with the same face and the same clothes.
3. Keep raw drawings in `.ai-cache/`, which isn't committed. Commit only the finished `.webp` files, their tags and the reference.

## Keeping what a game drew

An outfit goes in `worn-{name}/` beside the character's own, so that what they start in stays the same and this is used when they next put on something like it. A place or a stranger goes in as `campaigns/README.md` says. Take out anything that tells what happened, and redraw what isn't good enough.

## Look at every picture, large

Two arms, both joined to the body, and the right number of fingers. A shield hides the forearm and hand that hold it. Straight things are straight. Nothing floats: a cup is on its saucer and the saucer is in a hand. Somebody hurt by words touches no part of themselves, so that they never look injured. Then put a person's moods side by side and check that only the face and stance change.

Finish with `go run ./cmd/campaigner check {campaign}` and `go test ./internal/art`, which fails when someone's page has changed since they were drawn. If their looks haven't changed, only the recorded sum needs updating.
