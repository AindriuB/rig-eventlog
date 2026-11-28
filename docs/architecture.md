# Architecture

rig-eventlog is the shared event model for rig and rig-hq. The reasons and the surrounding system are in `/srv/dev/projects/rig-hq/docs/design.md` (sections "Repositories" and "Ingestion"); this file does not repeat them.

## Components

A single Go module, `github.com/AindriuB/rig-eventlog`, package `eventlog`, standard library only, versioned independently:

- event and payload types
- fold of events into task state (task, findings, notes, counters)
- merge and dedupe
- feed cursor

It is extracted from rig's `internal/store` (`/srv/dev/projects/rig`), which cannot be imported across modules. It has no storage, network or CLI code.

## Repository topology

Its own public repo, `github.com/AindriuB/rig-eventlog` (Apache-2.0). Consumers are rig and rig-hq, which sit as sibling directories under `/srv/dev/projects/` and are separate repos.

```
git clone https://github.com/AindriuB/rig-eventlog.git
```

## How they talk

There is no runtime. rig and rig-hq import it as a library. Its types and fold semantics are the contract between them.

## Boundaries that must not be crossed

- Stdlib only: no third-party dependencies.
- The event format is a compatibility promise. A change to how existing events encode or fold is a breaking change and needs a major version.
- No I/O or storage here; backends live in rig (git refs) and rig-hq (Postgres).
- rig's `internal/store/storetest` conformance tests must pass unchanged after rig moves onto this module.

## Decisions worth knowing

The exact API surface is decided during extraction (open question in rig-hq `docs/design.md`).
