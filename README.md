# Reclaimarr

A self-hosted app for deciding which media to keep, which downloads can stop seeding, and how much disk space a cleanup would really give back.

## The problem

Someone with a seedbox removes a torrent and its data. The file in the Plex library survives, because it is another hardlink to the same data, so no space comes back. Radarr still lists the movie and may download it again. Nothing shows them how those pieces connect.

Reclaimarr should let them sort by what has been watched, how well it has seeded, how old it is and how much room it takes, then choose exactly what disappears and see the true result before anything happens.

## What the owner requires

1. **Works across the Arr apps and torrent clients**, including more than one of each.
2. **Collects its own data.** No required stats service, cloud account, AI, telemetry or outside database.
3. **The owner stays in control.** Finding, previewing and doing are separate steps, and each system is its own choice.
4. **Runs on a seedbox** as a normal user, with limited access to files and no need for Docker.

## What is up to you

The language, framework, database, architecture, code layout, build order, screen layout, look, colors, icons and artwork. Nothing about those has been decided. Design the interface yourself, and make it something people enjoy using.

## Documents

| File | How to use it |
|---|---|
| [docs/what-it-does.md](docs/what-it-does.md) | Everything the finished app should be able to do. It says what, not how. |
| [docs/safety.md](docs/safety.md) | Rules for deleting, restoring and counting space. **These are firm.** This app deletes people's files. |
| [docs/services.md](docs/services.md) | Research notes on each service's API. Leads to check, not a build order. |
| [docs/checks.md](docs/checks.md) | Situations the app must get right, with expected answers for [the sample data](fixtures/demo.json). |

The sample titles, policies and numbers are made up.
