## ADDED Requirements

### Requirement: AntennaPod imports resume by primary key

A fresh AntennaPod item-state stream SHALL enumerate joined rows in ascending `FeedMedia` primary
key order and SHALL return an opaque, versioned checkpoint that exclusively identifies the last
durably emitted row. Resuming that checkpoint SHALL query only rows after that primary key and
SHALL NOT require a temporary sort.

#### Scenario: Resume a large import

- **GIVEN** an AntennaPod export with more than one import page
- **WHEN** a page callback durably records its checkpoint and a later stream resumes it
- **THEN** every remaining row is emitted exactly once in primary-key order
- **AND** rows at or before the checkpoint are not read by the resumed state query

#### Scenario: Callback does not commit

- **WHEN** a page callback returns an error
- **THEN** the stream stops without advancing the caller's last durable checkpoint

### Requirement: Existing AntennaPod checkpoints remain safe

The AntennaPod stream SHALL accept the former non-negative numeric checkpoint format. It SHALL
resume those checkpoints in the former feed-URL-and-GUID order, emit a versioned legacy checkpoint,
and preserve exact suffix semantics across further resumes. It SHALL NOT translate a legacy offset
to a primary-key boundary because the two orders are not equivalent.

#### Scenario: Resume a legacy checkpoint

- **GIVEN** row primary keys are in a different order from feed URLs and GUIDs
- **WHEN** the stream resumes a numeric or versioned legacy checkpoint
- **THEN** it emits exactly the suffix of the former ordered stream without gaps or duplicates

### Requirement: Checkpoints fail closed

An AntennaPod checkpoint with invalid syntax, an unsupported version, a legacy offset beyond the
source, or a keyset row absent from the current export SHALL fail before emitting an item.

#### Scenario: Checkpoint row is absent

- **WHEN** a keyset checkpoint names a `FeedMedia` row not present in the opened export
- **THEN** the stream returns an invalid-checkpoint error and emits no items
