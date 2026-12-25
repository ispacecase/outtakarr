# Safety and space rules

> The results described here are firm. Use whatever method achieves them, and improve on the suggested one where you can prove yours is at least as safe.

## What disappears?

| Selection | Result when two hardlinks are the only names for one file |
|---|---|
| Detach the job and retain data | Both paths remain. Estimated immediate recovery is zero. |
| Remove download entry only | Library still plays. Zero bytes recovered. |
| Remove library entry only | Download still exists. Zero bytes recovered. Check monitoring first. |
| Unlink both entries permanently | Count allocated blocks once as an estimate, subject to filesystem limits. |
| Move either surviving link to same-volume trash | Space stays occupied until the last link is purged. |

### Accounting algorithm

Expand every selected action to the complete set of directory entries it affects, including sidecars, hidden extras and pack members. Deduplicate paths and aliases. Check every dependent job, manager, viewer and retained path, including cross-seeds with different hashes. Count each physical object once per plan.

- If any known link survives, immediate recovery for that object is zero. A trusted link count larger than the selected entry count also means zero, even when a remaining link is unlocated. Flag the unknown owner for review.
- If counts conflict, the filesystem is inaccessible or allocation is unavailable, report unknown. Where supported on Linux use allocated blocks times 512 bytes. Never add file lengths as guaranteed savings.
- Only when every link is accounted for and removed may the plan count estimated allocated bytes. Reflinks, deduplication, snapshots, sparse allocation, open descriptors, provider quotas and delayed trash collection can change results. Exclude uncertain shared extents from target guarantees. Separate logical, estimated immediate, deferred and unknown totals.
- Group by actual storage pool. Never add two views of one pool. Measure before and after at the same scope. Label observed free-space change separately because concurrent writes may occur. Exclude uncertain bytes from automated targets.

### Policy evaluation

Use true, false and unknown for predicates. Missing required evidence cannot grant eligibility. Distinguish unconfigured optional integrations from configured but unreachable dependencies. Require explicit tracker policies, including AND vs OR for ratio and credited time. Evaluate each affected tracker independently. Client ratios are local evidence. Site-specific bonuses, hit-and-run status, freeleech and credit require trustworthy site evidence or remain unknown. Never promise immunity from tracker penalties.

Block protected items before scoring. Detect active playback, active writes, queued imports, pending unpack, partial watches, keeps, unmet obligations and retained consumers. No score bypasses a block. Offer policy changes separately from executing an existing plan. Explain each failure. Require complete observations before claiming long-term inactivity.

### Execution sequence

1. Build a read-only preview with affected paths, retained relationships, monitoring and exclusion choices, obligations, reasons, irreversible steps and per-volume estimates. Never silently add a broader action to satisfy a narrow request.
2. Confirm the frozen plan, or verify an explicitly enabled policy within its approved scope and limits. Lock resources in deterministic order. Recheck service identity, file identities, root health, active streams, policy, memberships and versioned facts. Expire on material change. A changed plan needs fresh approval.
3. Save a protected manifest of prior state and available restoration metadata. Back up torrent metadata only when authorized. Never claim the manifest restores file contents. Write a durable intent before every external effect.
4. Apply requested monitoring changes and verify. If preventing re-grabs is required and cannot be established, stop before removing data. Detach only selected jobs with verified keep-data semantics. Recheck remaining consumers. When a client or manager can only perform a broad delete, block that action unless its entire effect is proved and selected.
5. Assign one owner to each unlink. Prefer exact paths via the authorized agent. Use root-relative directory handles, reject traversal and symlink replacement, recheck identity immediately and block unsafe platforms or concurrent changes. Never recursively delete a directory by default. Separate permanent unlink from quarantine, with a distinct purge plan and expiry.
6. Reconcile affected manager records and list exclusions with explicit flags. Refresh only impacted library sections. Verify paths, jobs, monitoring and accounting. Report partial success precisely. Release locks and persist evidence.
7. On timeout, reconcile before retry. Never repeat an uncertain destructive operation blindly. Stop dependent steps, record recovery actions and resume only after validating current state. Restore quarantined files to conflict-free verified destinations. Restore manager settings or torrent metadata only where feasible. Require a new plan for irreversible retries.

### Automation limits

Default to manual. Assisted mode proposes plans. Automatic mode needs explicit volume scope, thresholds, cooldown, deletion count and byte caps, grace period, notification behavior and a kill switch. Suspend on stale evidence or abnormal volume changes. Test a 15% low-water trigger and 25% recovery target with hysteresis. Never let concurrent schedules double-select a file.

### Repair workflow

Compare sizes, then verify full content equality and recheck stable identities for duplicate candidates. Explain changes to permissions, ownership, metadata and future shared writes. Protect mutable files. Require same filesystem, an explicit repair preview, rollback copy or recoverable staging, atomic replacement where supported and post-repair verification. A shared title, hash label or matching size is insufficient.

## Facts must be honest

- Never infer that something was watched, met a tracker rule, belongs to someone or will free space when the evidence is missing. Unknown stays unknown.
- Never choose something to delete by matching its title.
- If a source fails or suddenly returns nothing, keep the last good information and block unsafe steps. An empty answer is not proof that something is gone.
- A download removed outside Outtakarr never causes a library file to be deleted. Show the mismatch instead.
- What the preview shows is exactly what runs.
- Time since completion is not seeding time, and local ratio is not tracker credit.

## Lessons from the earlier attempt

- A restore must stay tied to the folder that was checked, all the way through the move.
- After an uncertain result, block overlapping cleanups **and** provide a way to resolve it. A block that never clears is also a failure.
- Repairs must name the two exact files. If more than one could match, refuse.
- Measure space before and after on remote storage too, not only local.

## Two copies
- Only the copy next to the files has hands. A copy that is away has no folders, hosts or adapters, and every route to a file ends in a refusal.
- A cleanup chosen while home was out of reach is planned afresh at home. It runs once, and only if the fresh plan is the one that was agreed to and is at most a week old. Otherwise it asks again.
- Only an admin can make a code. A code works once and for fifteen minutes. AI keys, passwords, program keys and per-copy switches never cross, and nobody's unshared evenings do.

## Making a file smaller
- Off until somebody asks for it, one title or a chosen batch at a time. The preview shows the likely size, the time, and that the loss is for good.
- Room for both files is checked first. The original is untouched until the new one is whole, plays to the end, and has the same length, sound tracks and subtitles. A permanent delete waits until a media server or manager has taken the new one in.
- The torrent goes first and only when its seeding rules are met. Until then it says that no space comes back.
- The manager keeps the title and stops watching it. Putting the original back can restore the torrent and the watching.

## The town, the game and the AI
- No route the town or the game can reach removes, moves or changes a media file.
- The model answers with words and four small harmless fields. It is never given a key, a path or a route, and never the text of The Two Readings.
- A key belongs to one person, is sealed, never returned, never logged, and never crosses to another copy.
- Who watched what is shown only to that person unless they share it.
