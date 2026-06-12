# Spectator v1 (retired)

This is the original transcript-scraping spectator, replaced by the event-log
based app now at `apps/spectator/`. It is kept temporarily so a real play
session can be observed side-by-side before deleting it.

```bash
bun apps/spectator-v1/server.ts --port 3334   # view-only!
```

**View-only during comparison**: its input controls (respond, pause, mode,
interrupt) write the same `{playthrough}/spectator/` files as the live v2
server — using them would inject input into the real session twice.

Delete this directory once a real playtest on v2 looks right; git history
keeps it.
