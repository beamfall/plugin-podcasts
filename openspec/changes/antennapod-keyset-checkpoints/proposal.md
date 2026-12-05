# Resume AntennaPod imports by primary key

Ticket: [beamfall/core#195](https://github.com/beamfall/core/issues/195).

## Why

AntennaPod streaming currently sorts every joined episode by feed URL and GUID, columns which the
real export schema does not index. SQLite therefore writes a temporary sort B-tree. Its numeric
checkpoint also restarts at row one and discards the already imported prefix in Go. Repeated
interruptions make a large import repeatedly sort and scan the same rows.

## What changes

- Fresh streams follow the `FeedMedia` integer primary key and return an opaque, versioned keyset
  checkpoint containing the last durably emitted media row ID.
- A resumed keyset query starts after that ID and follows the same primary-key order, so SQLite
  neither sorts nor reads the completed prefix.
- Existing numeric checkpoints and their versioned legacy successor retain the old URL/GUID order
  and offset semantics. This compatibility route is intentionally slower but cannot skip or repeat
  rows from an import that began before the change.
- The compatibility `Items` enumeration follows the new stable primary-key order so a fresh
  `Stream` and `Items` remain identical.

## Non-goals

- Writing indexes or any other data to the operator-supplied AntennaPod database.
- Converting an in-progress legacy checkpoint to a keyset. The two orders cannot be mapped to one
  primary-key boundary without losing information.
- Detecting a replacement export when it contains the same media primary key. Source identity was
  not part of the former checkpoint contract.
- Changing OPML or Overcast checkpoint formats.

## Failure modes

- A malformed or unknown-version checkpoint fails before any item is emitted.
- A keyset checkpoint whose media row no longer exists fails closed rather than silently skipping
  to an unrelated numeric boundary.
- A legacy offset beyond the old ordered result fails as it did before.

## Acceptance evidence

- Schema-faithful legacy and current AntennaPod fixtures have no `USE TEMP B-TREE` step for the
  fresh or resumed keyset query.
- A deliberately reverse-sorted fixture proves numeric and versioned-legacy checkpoints resume the
  exact old suffix without gaps or duplicates.
- A large fixture proves a late keyset checkpoint returns only its remaining suffix, and importer
  conformance proves deterministic pages, exact resume, cancellation, and compatibility output.

## Rollback

Revert the change. Versioned keyset checkpoints issued by this version will be rejected by the old
plugin, so an interrupted import must restart from the empty checkpoint after rollback.
