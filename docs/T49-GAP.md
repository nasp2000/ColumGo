# T49 — Gap review (historical)

Date: 2026-11-30. This document recorded the initial gap review of the desktop
application against the project brief. It is kept for history; the gaps below
were closed in later batches, and the current release gates live in
[RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md).

## Original findings

At the time of the review the desktop shell still showed demo values while the
real functionality lived in the CLI, `core`, `store`, `service` and `doc`
layers:

- the pigeon table used demo rows and the search field had no handler;
- the pedigree screen used demo tree and contact data;
- dashboard cards showed fixed values instead of store totals;
- contacts had no screen and the pedigree footer looked for contacts under the
  wrong entity type;
- the family tree had no interactive view;
- portable archives had a marker file and wrote outside the executable folder
  when the marker was removed.

## Follow-up phases

1. Connect the menu and every screen to the store, add contact editing and
   removal end to end, and replace the demo dashboard values with real counts.
2. Add the interactive 3–6 generation family tree derived from stored parent
   links, with COI and generation controls.
3. Complete photo import with resizing, validation and A4 placement.
4. Add the flyer composer/templates, document records, CLI/GUI entry points and
   the golden IR/PDF tests.
5. Add the MCP server, portable packaging contracts, footprint measurements and
   automated clean-machine restore/migration checks.

## Current status

All phases are implemented. The desktop application is backed by the real
SQLite store, supports Windows and Raspberry Pi portable archives with data in
`ColumGoData/` beside the executable, and exposes the same domain through the
CLI and MCP server. The temporary measure tests, package self-tests and
clean-machine tests run in CI. Windows and Raspberry Pi portable archives are
the only distributions, with data kept beside the executable.
