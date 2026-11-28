# Architecture

**Status:** Current technical design baseline. Parts of [multi-device operation](#multi-device-operation)
are not built yet; that section says which. Remaining open details are listed [at the end](#open-items).

This document owns technical design: components, responsibilities, boundaries, interfaces, algorithms,
data/storage representations, lifecycle, and trade-offs. Requirements are owned by
[requirements.md](requirements.md); this design must satisfy them rather than redefine product behavior.
It describes intended design, not verification evidence.

## System boundary

eventlog is an embedded Go library. Storage is a local directory or, through a web provider, a shared
folder (Google Drive). Each device runs at most one eventlog process for a log and writes only its own
per-device log; many devices may share one log with no central coordinator (D-056, D-060). Within a
process, many goroutines may use the library concurrently. Consumer Event/Channel domain semantics
remain outside the library; the consumer explicitly selects persisted fields.

The public preparation entry point is `PrepareLog[TEvent, TChannel]`. `TEvent` is a concrete Event type constrained by the common `Event` interface; `TChannel` is a concrete Channel type constrained by `Channel`. `PrepareLog(ctx, newEvent, newChannel)` takes two constructor factories (D-049): `newEvent func(chan<- func() error) TEvent` and `newChannel func(chan Event, chan *ChannelError) TChannel`. eventlog creates every channel those factories receive; the consumer stores them and returns them from `Event.Transaction()`, `Channel.Notifications()`, and `Channel.Errors()`. The Event interface is `Fields() Fields` plus `Transaction() chan<- func() error`; the Channel interface is `Fields() Fields`, `Notifications() <-chan Event`, and `Errors() <-chan *ChannelError` (D-052). These approved contracts must not be expanded or changed without explicit user approval.
Consumers receive values, not a Log handle; internal Log owns append/read/next, persistence, recovery,
change manager, synchronization and lifecycle. No public Log handle or
Append/Read/Next/Close/Flush/Compact API is approved.

Runtime configuration is mandatory and independent of generics/Context: `Config(options ...Option) error`
with required `WithStorage(storage)`, where storage is `Local{Directory}` or `Web{SettingsFile,
DeviceStateDirectory}` (D-068; `Web` is not built yet). Config validates before publishing; nil, duplicate, missing
and invalid options fail, and validation failure is retryable. Successful config is immutable and
one-time; repeated or late calls match `ErrConfigAlreadySet`. PrepareLog before Config matches
`ErrConfigNotInitialized`. Relative paths become absolute, lexically cleaned at Config time (no symlink
resolution); Config does not create storage, PrepareLog does. Config and first initialization are
coordinated: concurrent PrepareLog callers await the same attempt and honor their own cancellation;
failed initialization may retry with frozen config. Context carries cancellation/deadline only;
configuration is not inferred from Context or environment.

## Preparation and registration

Both generic arguments to PrepareLog must be concrete pointer types satisfying Event and Channel.
PrepareLog checks this constraint at runtime and returns an error before exposing prepared values if
either argument is not a pointer. The factory and heterogeneous notification stream are defined in the
System boundary section; the rules below specify internal registration and runtime resolution.

Compatible repeated preparations reuse the same live Event and Channel pointer instances. Event instance
reuse follows canonical Event identity. Channel runtime reuse follows canonical Channel identity, not
merely the concrete Channel Go type. Type/schema registration, Event instance identity, and Channel
runtime identity are separate registry concerns. A concrete Channel type may represent multiple logical
Channels; different concrete Event types may share one logical Channel runtime.

Preparation invokes the supplied Channel factory to create a candidate and derives its canonical Channel
identity from the candidate's exposed fields. Runtime lookup and candidate adoption are one atomic
operation: an existing logical Channel reuses its existing pointer, runtime, and single Reader progression;
otherwise the candidate is adopted and the runtime is created. The factory is a constructor only. It must
not start goroutines, open external resources, or perform other external side effects, because its
candidate may be discarded when an existing runtime is reused.

After the Channel runtime is resolved, preparation invokes the Event factory with that Channel's shared
transaction channel, so the consumer can set the Event's identity and initial fields in its constructor
(D-049). The candidate's `Transaction()` must return the channel it received. Its canonical Event identity
selects the live instance: an existing logical Event on that Channel reuses its pointer and the candidate is
discarded; otherwise the candidate is adopted. A Channel may therefore hold many live Events of one concrete
type, one per logical Event identity. Preparation persists nothing; only transactions create occurrences.

Concrete Event decoder registration is derived internally from the concrete TEvent generic argument.
A successful registration remains available for the Log runtime lifetime and is keyed by concrete Event
type plus exposed field-name schema, not by Channel. Re-registering the same type/schema reuses the
registration. Re-registering the same concrete type with a different schema fails with a typed
schema-conflict error and does not replace or mutate the existing registration or Readers using it.

Historical replay for a logical Channel waits asynchronously until every decoder required by its committed
history is registered. A missing decoder causes an indefinite wait rather than an arbitrary timeout or a
fatal error solely due to absence; replay proceeds when the decoder registers. The first preparation must
not block subsequent Event-type preparations. Unknown or undecodable persisted Event types fail closed.
No additional consumer-facing registration, activation, acknowledgement, start, stop, or close operation
is part of the API.

## Package layout

The module is one public package plus internal packages that consumers cannot import (D-053). The public
API is defined only in the root package `eventlog`; internal packages never define public types.

| Package | Responsibility |
|---|---|
| `eventlog` (root) | Public API (`Config`, `PrepareLog`, field selectors, `Event`, `Channel`, `ChannelError`) and the process runtime: Channel runtimes, Readers, transaction processors, and decoder registry |
| `internal/identity` | UUID representation and canonical v1 identity encoding with UUID v5 derivation |
| `internal/fieldschema` | Resolving field selections into schemas; typed value capture, encoding, decoding, rollback, and copies |
| `internal/record` | Record types, framing, encoding, embedded canonical JSON Schemas (`internal/record/schemas/`), checksums, and transaction and stream validation |
| `internal/storage` | Segment store, manifest, derived index, recovery, and compaction, expressed as file operations through `internal/filesystem` |
| `internal/filesystem` | The file-system boundary (D-054): an HTTP client used by `internal/storage`, a localhost HTTP server started by `storage.Open`, and a single `Backend` interface the server delegates to. The OS backend uses the local file system and the ownership lock |
| `internal/causal` | Hybrid logical clock used for causal metadata (D-064) |
| `internal/googleauth` | Google sign-in client: loopback OAuth with PKCE, code exchange, token refresh, and the Google ID token (D-080) |
| `internal/drive` | Drive v3 client (D-079) |
| `internal/firebase` | Firebase Authentication and Realtime Database client (D-079) |
| `internal/changeboard` | Reads the change board (D-063) through `internal/firebase` and streams it as the file-system boundary's generic change events (D-083) |
| `internal/drivebackend` | The file-system boundary's backend for the `eventlog` folder on Google Drive, composing `internal/drive` (D-085) |
| `internal/googletest` | Test-only in-process emulator of the Google services above (D-078, D-081) |

![The packages in six layers with a shared foundation on the left, and every dependency between packages](diagrams/package-layers.svg)

The [layer diagram](diagrams/package-layers.svg) places every package discovered by `go list` for Linux or Windows in its layer, including packages with no dependency edges, in call order from code outside the module down to the network, and draws every detected dependency between packages. The generator computes dependencies from source (D-086); the SVG is the only generated package-graph artefact. CI regenerates it from the code. `internal/identity` and `internal/causal` form a shared foundation used by layers 1 to 3; they import nothing from the module. Calls run downward, with these exceptions, each drawn: `internal/drivebackend` imports `internal/filesystem` for its types and `internal/changeboard` calls `filesystem.IsFilePath`; and calls of code supplied from outside the module: the application's factories, transactions, `Fields()`, `Storage`, and selectors, and today, from tests only, the token functions of `internal/drive` and `internal/changeboard` and the server's change-event source. The server calling the web backends and `internal/googleauth` supplying the tokens are drawn as planned: no production code makes those connections yet. Some calls skip layers, such as eventlog calling `internal/fieldschema` and importing `internal/record` for its types. The local disk block shows every package that reads or writes files or runs programs, and the network layer every package that uses the network.

Dependencies point one way: `identity` ← `fieldschema` ← `record` ← `storage` ← root, with `storage` →
`filesystem`; `causal` is used by `record`, `storage`, and the root. The Google service clients,
`changeboard` (which uses `firebase` and `filesystem`), and `drivebackend` (which uses `drive` and `filesystem`) are provider packages: only the web backend
behind the file-system boundary will use them, and no core package imports them. Tests live beside the
code they test.

### File-system boundary (D-054)

`internal/storage` performs no operating-system calls. It calls the `internal/filesystem` client, which
speaks HTTP to a server bound to `127.0.0.1` on a random port and authenticated by a per-process random
bearer token. Client and server speak only HTTP/2 over cleartext TCP with prior knowledge (RFC 9113
section 3.3), and the client holds at most one connection, so every concurrent request is a stream on a
single long-lived connection (D-055). That avoids ephemeral-port exhaustion from TIME_WAIT churn and keeps
descriptor use constant as Channels grow; the deprecated `Upgrade: h2c` mechanism is not used. The
research behind this choice is in [docs/research/os-connection-limits.md](../research/os-connection-limits.md); the server is started and stopped with the store and is invisible above `internal/storage`.
Paths are slash-separated and relative to the storage root; the server rejects absolute paths and `..`.

| Operation | Request | Contract |
|---|---|---|
| Read a byte range or whole file | `GET /files/{path}` with optional `Range: bytes=a-b` | Missing file is 404 |
| List a folder | `GET /dirs/{path}` | JSON array of `{name, dir}` |
| Create a folder | `PUT /dirs/{path}` | Idempotent |
| Create an empty file only if absent | `PUT /files/{path}` with `If-None-Match: *` and no body | Existing file is 412; durable on success |
| Atomically replace a file | `PUT /files/{path}` with the content | Readers see the old or new content, never a mix; durable on success |
| Append | `POST /files/{path}?op=append` with the bytes | Returns the new size; appends are ordered |
| Truncate | `POST /files/{path}?op=truncate&size=N` | |
| Sync | `POST /files/{path}?op=sync` | Earlier appends are durable on success |
| Rename | `POST /files/{path}?op=rename&to={path}` | Atomic; replaces the target; durable on success |
| Delete | `DELETE /files/{path}` | Missing file is 404 |
| Acquire / release ownership | `POST /locks/{name}`, `DELETE /locks/{name}` | Held lock is 409; the OS backend's lock is released by the operating system when the process exits |
| Stream generic file-change hints | `GET /events` (server-sent events) | Optional backend capability; unavailable backends return a generic unavailable signal; events are hints, and storage remains authoritative |

The server enforces these contracts for every backend, so recovery's guarantees (exclusive create, atomic
replace and rename, truncation, sync before success, offset reads) do not depend on the backend.

## Internal components


- **Identity encoder:** Canonically encodes type identity, exposed field-name schema, and designated
  identity field name/value; non-identity field values are excluded from logical ID so updates retain
  identity. UTF-8 names sort bytewise, variable components/counts use uint32 big-endian framing,
  primitive tags and exact widths/bits are explicit. UUID v5 uses fixed namespace
  `26612f1d-f648-483a-9cfe-59c18f113891` and separate Event/Channel domain prefixes
  (`eventlog\\x00event\\x00v1\\x00`, `eventlog\\x00channel\\x00v1\\x00`).
- **Record serializer/schema validator:** Encodes versioned strict JSON records as NDJSON and validates
  each record against the schema matching its `schema_version`. Standalone schemas are canonical; runtime
  embeds those files using `go:embed`.
- **Append transaction writer:** Coordinates concurrent appends, sequence assignment, transaction
  records and first-class Commit marker. New Channel and Event records are one transaction; validation
  failure writes nothing. Recoverable atomicity uses Commit and rollback/truncation for interrupted
  writes.
- **Segment manager:** Writes authoritative segment files, rotates at transaction boundaries, and
  maintains ordered global record sequence. A transaction exceeding target segment size may be placed
  alone in an oversized segment.
- **Recovery/index manager:** Validates manifest, segment generation, records, sequences, transaction
  Commit IDs/count/checksums and derived index. Incomplete trailing transaction truncates to its start;
  index is rebuilt from segment source if missing/inconsistent and atomically replaced.
- **Reader/tailer:** One unified Reader progression per runtime Channel follows committed history from
  replay into the live tail (see [Reader behavior](#reader-behavior)).
- **Compactor:** Produces replacement segments/index without modifying reader-pinned files,
  validates/checksums and syncs them, finalizes, atomically switches manifest/index, and deletes old
  generations only after the last reader releases its pin.
- **Transaction processor:** One worker per logical Channel runtime receives transaction functions from
  that Channel's shared, bounded transaction channel, applies them in send order, validates the result,
  rolls back rejected changes, and group-commits accepted changes (see Transactions).
- **Notification dispatcher/backlog:** The Channel interface exposes `Notifications() <-chan Event` and `Errors() <-chan *ChannelError`. One Channel owns one heterogeneous notification stream and one shared error stream. No `Notify` callback/sink method, public helper struct, or consumer embedding requirement is permitted. eventlog delivers immutable concrete Event snapshots after commit. The error stream carries `*ChannelError` values (D-052); its delivery rules are specified under [Transactions](#transactions). Retry, backpressure, and crash-boundary rules are specified under [Notification delivery](#notification-delivery).

### Registry key implementation boundary

The registry-key representation is an internal implementation detail (D-039): it is never persisted or
exposed, and may be any representation that preserves the registration, reuse, and conflict rules in
[Preparation and registration](#preparation-and-registration). In particular, distinct logical Channels
of one concrete Go type keep separate live pointers, runtimes, and Readers.

## Field selection, reconstruction, and identity integrity

Consumers implement `Fields() Fields` on their Event and Channel pointer types and select direct fields
using typed selectors. FieldOf accepts func(*T) *V for a non-nullable field; FieldOfNullable accepts
func(*T) **V for a nullable field; IdentityOf accepts func(*T) *U, where U has underlying type [16]byte,
and designates the UUID identity field (D-044). Exactly one IdentityOf selector is required per Fields()
declaration; the identity field is part of the exposed schema. Field names are inferred, selectors
must resolve to exactly one direct field, and named primitive types are supported. Nil remains distinct
from a pointer to the zero value.

Historical occurrences are reconstructed into fresh concrete Event pointers and never replace the
prepared live Event pointer; the live instance's selected fields are set to the converged current state
(D-075). Notification snapshots are immutable and independent of live values,
persistence storage, and other notification snapshots. Historical Channel snapshots are likewise
separate from the live Channel pointer. Concrete primitive types, widths, and nullability are preserved.

The zero UUID is never a valid identity. PrepareLog fails when either factory's candidate has a zero
identity (D-045, as revised by D-049). A prepared Event or Channel identity is immutable: a transaction
that changes it is rejected as invalid state and rolled back (D-051). It does not create another logical
Event, rewrite identity, or alter existing occurrences or HEAD.

## Record model and identity

The record envelope supports three kinds: `channel`, `event`, and `commit`. Each record carries `schema_version: 1` and a global
sequence number. Envelope includes version, sequence, kind and type-specific data; Channel payload
contains ID/type/fields, Event payload contains ID/channel_id/type/fields, and Commit payload contains
transaction ID/count/checksum. Versioned JSON is stored as NDJSON; there is no log header.

- **Channel identity:** concrete Channel type, exposed field-name schema, and designated identity field
  name/value, canonically encoded and UUID v5. The selected identity field must contain a UUID;
  nullable or arbitrary primitive identity types are forbidden. Non-identity changes retain logical identity but update
  the Channel snapshot. A Channel-only mutation does not create an Event occurrence; the next Event
  occurrence uses the latest Channel snapshot. Earlier occurrences keep their original Channel
  association. Identical physical Channel records are deduplicated.
- **Event identity:** global and independent of Channel. It is based on concrete Go Event type, exposed
  field-name schema, and designated identity field name/value, canonical encoding and UUID v5. The
  consumer-selected identity field must contain a UUID, not an arbitrary primitive or nullable value.
  Non-identity data changes keep logical ID and create new physical occurrences.
- **Occurrence/HEAD:** each accepted transaction change to an Event's selected fields creates an immutable physical
  occurrence associated with one Channel. Older occurrences remain in history. Within one device's log
  the highest-sequence occurrence is HEAD; across devices the current state is chosen by the
  [conflict rule](#delivery-conflicts-and-remote-changes). Logical promotion is not a separate record.
- **Transaction ID:** the global sequence of the first transaction record. A persisted transaction
  belongs to one Channel and contains one or more Event occurrences, each optionally preceded by a
  Channel record carrying the Channel snapshot that occurrence was made with, then one Commit (D-050).
  A Channel record is written only when the Channel is new or its snapshot differs from the last one
  written.
- **Sequence:** global across the records and segments of one device's log; Commit consumes a sequence
  but is excluded from transaction record count and checksum. Across devices, order comes from causal
  metadata (see [Delivery, conflicts, and remote changes](#delivery-conflicts-and-remote-changes)).

Duplicate physical records are reconciled during recovery (see [Open and recovery flow](#open-and-recovery-flow)).

## Typed field encoding

Persisted values use strict type-tagged JSON objects. Strings and bools are native JSON; integers are
decimal strings to avoid parser precision loss; float32/float64 are lowercase raw IEEE bit-pattern hex
(8/16 digits) preserving width and signed zero; null is type-only. The designated identity field is
persisted as a `uuid`-tagged value holding the lowercase canonical hyphenated text, so reconstruction
restores it and recovery can re-derive and verify the record's logical identity (D-044). JSON Schema uses strict variants,
required keys, fixed type tags, and no extra properties to validate representation; Go validates exact
integer bounds and non-finite float rejection. Schemas are versioned canonical standalone files under
`internal/record/schemas/` and embedded from those same files using go:embed. Named primitive types use underlying
kinds.

Permanent v1 identity type tags: Null `0x00` (no payload), String `0x01` (UTF-8), Bool `0x02` (one byte
0/1), int `0x10` (8-byte signed BE), int8 `0x11` (1-byte signed), int16 `0x12` (2-byte signed BE), int32
`0x13` (4-byte signed BE), int64 `0x14` (8-byte signed BE), uint `0x20` (8-byte unsigned BE), uint8
`0x21` (1-byte unsigned), uint16 `0x22` (2-byte unsigned BE), uint32 `0x23` (4-byte unsigned BE), uint64
`0x24` (8-byte unsigned BE), float32 `0x30` (4 raw IEEE bytes), float64 `0x31` (8 raw IEEE bytes). Go
int/uint are fixed 64-bit regardless of architecture; named types use underlying tags. Nullable nil uses
Null, non-nil uses primitive tag. UUID identity uses its dedicated permanent tag `0x03` followed by exactly 16 canonical UUID bytes. Unknown or unassigned tags fail recovery; tags are permanent and reserved ranges
remain unused.

The UUID v5 namespace and the Event and Channel domain prefixes are listed under Identity encoder in
[Internal components](#internal-components).

Canonical identity encoding is separate from JSON: fixed encoding-format version, domain prefix,
UTF-8 package path and runtime-provided concrete type name, exposed field-name schema, and designated
identity field name/value. The concrete type is identified using the reflected type's `PkgPath()` and
`Name()`. Go aliases do not create distinct identities: reflection resolves an alias to the aliased type,
so its package path and name are those of the target type. For an instantiated generic named type, the
runtime-provided instantiated name is used as an opaque UTF-8 component; eventlog does not parse,
reconstruct, or separately encode generic type arguments. Non-identity values are excluded from logical
identity. Schema field names sort bytewise UTF-8; variable component lengths/counts use uint32 big-endian
framing. The exact byte layout is in [Canonical identity byte composition](#canonical-identity-byte-composition).

This naming rule relies on Go reflection's runtime type naming, not a separately specified stable
serialization format. Go does not guarantee that the reflected name of an instantiated generic type is
byte-for-byte stable across Go toolchain versions. Consequently, v1 identity compatibility across
toolchain versions is not guaranteed where the runtime-provided package path or name changes; such a
change can prevent existing persisted type identities from matching.

## UUID identity representation

Event and Channel identity fields must have Go underlying type [16]byte. The unnamed [16]byte type and
named types with that underlying type are accepted. The canonical UUID payload is the 16 array elements
in index order (value[0] through value[15]). No string parsing, textual normalization, integer endianness
conversion, or external UUID dependency is involved. Nullable UUID identity fields and all other
underlying types are rejected (D-024). In the identity encoding, the UUID uses the permanent tag `0x03` (D-035).

## Canonical identity byte composition

The canonical identity payload after the domain prefix is:
1. Format version byte `0x01`.
2. Type package path: UTF-8 bytes framed by u32 BE byte length.
3. Concrete type name: UTF-8 bytes framed by u32 BE byte length.
4. Schema field count: u32 BE, followed by each field name sorted bytewise by UTF-8 bytes and framed by u32 BE byte length.
5. Identity field name: UTF-8 bytes framed by u32 BE byte length.
6. Identity value: the permanent UUID identity type tag `0x03`, followed by the UUID's canonical 16 bytes. The identity field must be part of the exposed schema and UUID-typed; nullable and arbitrary primitive identity values are forbidden.

The format byte is intentionally redundant with the domain prefix's v1 marker.

Metadata keys and values must be valid UTF-8 (D-036). Reject invalid UTF-8 before persistence and during recovery; do not replace, normalize, or otherwise transform metadata bytes. Canonically equivalent but byte-distinct Unicode strings remain distinct.

### Canonical identity framing limits (v1)

The canonical identity encoding has explicit limits, measured in UTF-8 bytes for strings:
- Type package path: at most 4 KiB.
- Concrete type name: at most 4 KiB.
- Each exposed schema field name: at most 4 KiB.
- Exposed schema field count: at most 1,024.
- Complete canonical identity input: at most 1 MiB, including the Event/Channel domain prefix, format byte, all framing bytes, and identity value.

The 1 MiB aggregate limit applies in addition to the individual component and field-count limits; a payload that satisfies every individual limit but exceeds the aggregate limit is invalid. Enforce all limits when deriving an identity before persistence and when validating/recovering persisted identity data. Exceeding a limit produces an explicit error; values are never truncated. These limits govern canonical Event/Channel identity encoding only and do not establish limits for unrelated append-log records or metadata values.

These limits are D-038.

## Append transaction flow

1.  Resolve selector bindings on direct fields; infer field names and require exactly one field-pointer
   match. Validate all Event and Channel fields, nullability, types, ranges and finite floats before any
   persistence. Validation failure leaves log unchanged.
2.  For each occurrence in the batch, determine whether its Channel snapshot differs from the last Channel record written.
3.  Assign consecutive global record sequence numbers to transaction records and Commit.
4.  Serialize each needed Channel record followed by its Event occurrence as newline-terminated NDJSON.
5.  Compute SHA-256 over exact serialized transaction-record bytes including terminating newlines;
   exclude Commit bytes and newline.
6.  Write Commit marker last. It contains transaction ID (first transaction record sequence),
   transaction-record count (Channel/Event records only), and checksum. Commit is first-class and has its
   own global sequence.
7.  Persist transaction on segment source; atomically update derived index metadata/HEAD/associations.
   Notify dispatcher only after successful commit.

New Channel and Event records are fully atomic: no partial Channel or Event is persisted on invalid
fields. Write interruption/crash must not expose partial append;
recovery truncates incomplete transaction from its start. Partial Commit is treated as incomplete
transaction. Append returns an internal error; no consumer-facing Append API is approved. Recoverable
atomicity is distinct from power-loss durability before sync.

## Transactions

Consumers change Events and Channels only through transactions (D-049). A transaction is a
`func() error` sent on an Event's `Transaction()` channel. All Events of one logical Channel share that
Channel's transaction channel, so every transaction for the Channel is applied strictly in send order;
different Channels proceed independently. The channel is buffered with a fixed internal capacity; senders
block only when it is full, which bounds memory (D-050). Reading live fields safely also requires a
transaction.

The Channel's transaction processor runs each function on its own goroutine, so only eventlog writes the
live instances while a transaction runs. For each transaction it snapshots the Channel and every live Event
of that Channel, runs the function, then validates the result. A transaction is rejected when the function
returns an error (`TransactionRefused`), panics (`TransactionPanicked`), or leaves invalid state
(`InvalidState`): a changed identity, an invalid field value, or a Channel change without any Event change
(D-051). Channel fields change only inside a transaction that also changes an Event. A transaction that
changes nothing is accepted and persists nothing. Each changed Event in an accepted transaction becomes one
occurrence carrying the Channel snapshot after that transaction.

Accepted transactions are group-committed (D-050): the processor keeps applying queued transactions and
commits them as one atomic persisted transaction when the queue is empty or the batch reaches a fixed
internal size. Notifications follow only after the commit.

Failures keep the prefix and reject the rest (D-051). When a transaction is rejected, its changes to the
selected Channel and Event fields are rolled back; the accepted transactions before it in the batch are
committed; and the failure is reported. If a commit fails (`CommitFailed`), every transaction in the batch
is rolled back. Rollback restores only selected fields; unselected consumer fields are not tracked.

A rejection pauses the Channel until the consumer receives the error (D-052). The error channel is
unbuffered, so receipt is the acknowledgement. After receipt, every transaction still queued, which was sent
before the consumer knew of the failure, is rejected without being run. Processing then resumes with later
sends. If the Channel's streams have already closed after a fatal Reader error, rejected transactions are
rolled back without pausing.

`ChannelError` has `Kind` (an `ErrorKind`: `TransactionRefused`, `TransactionPanicked`, `InvalidState`,
`CommitFailed`, `ReaderFailed`, `DeliveryFailed`, `WriteNotPermitted`, `ConcurrentChange`, `HistoryMissing`;
`AuthorizationRequired` and `ChangeEventsUnavailable` are approved for web storage but not built), `Cause` (the consumer's error, the panic value, the
field problem, or the I/O error, also returned by `Unwrap`), and `Events` (isolated copies of the attempted
values of each Event the failed transaction changed, or of every Event in the batch for `CommitFailed`). Its
message names the Channel identity, the kind, the Event types and identities, and the cause. `ReaderFailed`
and `DeliveryFailed` are fatal for that Channel's Reader: the error is offered to the consumer, then the
notification and error streams close.

Storage that refuses this device's writes (D-068) reports `fs.ErrPermission` through the file-system
boundary (HTTP 403). The store then opens read-only: it writes nothing, takes no ownership lock, ignores an
incomplete trailing transaction instead of truncating it, and keeps a rebuilt manifest or index in memory.
While writes are refused, transactions still run (D-072): one that changes nothing is accepted, so live
fields can be read safely inside a transaction; one that changes an Event is rolled back and refused with
`WriteNotPermitted`, carrying the attempted Events, under the prefix rule. Replay and notifications
continue. A permission error during a commit reports `CommitFailed` with that cause, and later changes are
refused with `WriteNotPermitted` until the next start.

## Open and recovery flow

A missing storage structure is initialized automatically during PrepareLog. The first active segment is a
zero-byte NDJSON file; no header record is written. Existing storage is recovered before it becomes
available. Runtime Channel resolution or creation is not attempted until this recovery has completed successfully.

Recovery order:
1.  Acquire this device's one-process lock.
2.  Validate the manifest and identify its active generation/segment set.
3.  Validate active segment files, record schemas and sequence continuity.
4.  Validate transaction boundaries, Commit IDs, record counts and checksums.
5.  Truncate an incomplete trailing transaction (including partial Commit) from its transaction start.
6.  Validate or rebuild the generation-bound index from validated authoritative segments; atomically
   replace it if needed.
7.  Clean orphan/temp artifacts only after finalized source segments validate and cleanup is safe.
8.  Open for append and start the channel-scoped Readers.

This is the recovery of the device's own log. Other devices' logs are read read-only and never repaired
(see [Delivery, conflicts, and remote changes](#delivery-conflicts-and-remote-changes)).

A complete newline-terminated malformed record, unknown kind/tag, unsupported schema, duplicate/invalid
sequence, missing Channel reference, or invalid fields is corruption; never silently skip it. Expose only
fully committed transactions. Segments are authoritative; index never overrides them. Existing storage
with missing/corrupt manifest can recover only if exactly one complete generation is unambiguous;
otherwise fail closed. Never choose a generation by filename. Recovery ignores temporary compaction files
and cleans them only after finalized source segments validate.

Duplicate reconciliation: identical physical copies at the same sequence are deduplicated. Same sequence
with different content is corruption. Channel records with same ID and identical data may deduplicate;
conflicting data for one ID is corruption. Same logical Event ID at distinct sequences represents valid
history and is retained; highest sequence determines HEAD, latest association and ordering. Compaction
preserves original sequences and must not promote older occurrences because of duplicate copies.

## Reader behavior

Exactly one internal Reader progression serves each runtime Channel, never all Channels. It follows one
continuous path from the earliest committed occurrence still pending delivery through current commits,
with no replay/live mode transition, mode-specific cursor, or handoff boundary (D-028). Within this
device's log, occurrences are read in sequence order; occurrences from other devices are merged in by
causal delivery (see [Delivery, conflicts, and remote changes](#delivery-conflicts-and-remote-changes)).
When caught up, the Reader waits for a wake-up hint (a local commit or a refresh of other devices' logs)
and then rechecks the authoritative committed logs; hints may coalesce or be missed and never determine
completeness. Do not create separate historical and live Readers or combine independent typed Readers to
construct the heterogeneous notification stream.

Consumers do not provide or receive sequence numbers, cursors, or offsets. The Reader reconstructs each
committed Event into a fresh concrete Event pointer through the internal decoder registry; no occurrence
wrapper is part of the consumer API. Corruption, unknown persisted Event types, and decode failures are
errors, never silently skipped. Context cancellation and explicit errors are required.

## Notification delivery

- No notification is emitted before its Commit succeeds. Delivery never rolls back or deletes a committed
  Event.
- Slow consumers apply backpressure to the Channel's delivery, never to append or persistence. The
  in-memory pending-delivery buffer is finite; when it is full, the Reader waits and resumes from its held
  position (D-033).
- The Reader advances only after an occurrence is safely transferred to pending delivery. Pending
  notifications are reconstructed from the authoritative committed log; there is no second durable
  queue (D-025).
- A failed delivery retries the same occurrence with internal bounded backoff and a finite retry limit;
  later occurrences cannot overtake it. Retry exhaustion terminates that Channel's Reader with
  `DeliveryFailed` (D-032). Other Channels continue independently.
- On the next process start, committed occurrences whose notifications were not delivered are delivered
  before newer ones. Delivery has no consumer acknowledgement, so duplicates may occur around a crash;
  exactly-once processing is not guaranteed.

## Runtime lifecycle

The runtime is process-lifetime scoped (D-034). Once initialized, it owns storage, transaction
processors, Channel runtimes, Readers, and delivery workers until the operating system terminates the
process. The Context passed to `PrepareLog` governs only that caller's preparation and waiting; canceling
it does not stop shared workers or affect other callers (D-026). Consumers receive no `Start`, `Activate`,
`Close`, or other lifecycle controls.

There is no library-managed shutdown: eventlog registers no process-exit hooks or signal handlers, and
does not drain notifications, close streams, or perform a final sync at exit. An incomplete append is
discarded by recovery on the next start; writes not yet synced are not promised to survive power loss
(see [Durability](#durability-segment-management-and-compaction)).

A fatal Reader error (`ReaderFailed` or `DeliveryFailed`) terminates only that Channel's Reader: the
error is offered on `Errors()`, then the Channel's notification and error streams close. Committed
history stays recoverable, and the runtime keeps running.

## Durability, segment management and compaction

Automatic sync occurs every 1 second or 1 MiB of pending writes, whichever comes first. There is no
public Flush or Close operation and no final library-managed sync at process exit. Writes not yet synced
are not promised to survive power loss; process termination recovery applies to the committed records
that remain present in the authoritative append log.

Storage layout of a `Local{Directory}` (D-060, D-062): the device state folder belongs to this device and
is never shared; the `eventlog` folder is the log, in which each device writes only its own folder.

```text
<Directory>/
├── device/
│   ├── device.json          this device's identity, generated on first start
│   └── lock                 this device's one-process lock
└── eventlog/
    ├── log.json             the log's permanent identity, generated once
    └── devices/
        └── {deviceID}/
            ├── manifest.json
            ├── index.json
            └── segments/
                ├── segment-000001.ndjson
                └── ...
```

Unreadable or invalid `device.json` or `log.json` fails closed; neither is ever regenerated over an
existing file. Losing the device state makes the machine a new device with a new folder under `devices`.

Segment IDs are monotonic and never reused (including compaction), distinct from global record sequences.
Finalized segments are immutable; only the active segment is writable. Rotate only at transaction
boundaries against a fixed target size; oversized transaction may occupy its own segment.

The versioned manifest identifies the active finalized segment set/generation and next segment ID; it
contains no event payloads. Example:

```json
{
  "format_version": 1,
  "generation": 3,
  "segments": ["segment-000004.ndjson", "segment-000005.ndjson"],
  "next_segment_id": 6
}
```

Manifest replacement is the atomic generation-switch/compaction commit point: write temporary manifest,
validate, sync, atomically replace. Old files remain until switch is finalized. Orphans are recovery
candidates, not authoritative. Ambiguous complete generations fail rather than guessing.

The index is derived, generation-bound and rebuildable. It contains Event IDs, Channel associations,
HEAD/latest occurrence, global sequence, segment ID and byte offsets. Missing/stale/inconsistent index
rebuilds from validated authoritative segments and is atomically replaced.

Compaction is triggered internally (D-048): after a segment rotation, when the number of finalized segments
reaches a fixed internal threshold, eventlog consolidates all finalized segments into one replacement
segment. Every record, sequence number, and transaction is preserved byte-for-byte; compaction reduces file
count and never removes history. The threshold is internal test/implementation policy, not public
configuration.

Compaction protocol: build replacement segments/index without modifying reader-pinned files →
validate/checksum → sync → finalize/rename → atomically switch manifest/index → retain old generation
while readers pin it → delete after last pin releases. Temporary files are ignored during recovery and
cleaned only after finalized source segments validate. New readers bind to the switched generation;
existing readers continue on their pinned generation.

## Implementation notes

The implementation follows the [package layout](#package-layout). Internal policy values (notification
buffer 64, transaction buffer 64, batch limit 64 transactions, five delivery attempts with doubling backoff
from 10 ms, target segment size 64 MiB, compaction at 8 finalized segments, sync every 1 s or 1 MiB) are
implementation/test policy, not public configuration. The device's one-process lock is an OS-held lock file
(`flock` on Linux, an unshared handle on Windows), taken through the file-system boundary's lock route and
released by the operating system when the process exits. The derived
index is held in memory and persisted to `index.json` at sync points; recovery always revalidates every
segment and replaces a stored index that does not match. The OS backend keeps one open handle per file and
closes it before the file is renamed or removed, which Windows requires. The file-system client multiplexes every
request over one HTTP/2 connection (D-055). A Reader fetches up to 64 consecutive occurrences of its Channel
from one segment, at most 1 MiB, with a single ranged read rather than one request per occurrence. Every process start replays a Channel's full committed
history, because delivery has no acknowledgement.

## Portability and dependencies

Use only Go standard library dependencies, with one approved exception (D-046):
`github.com/santhosh-tekuri/jsonschema/v6` validates records against the embedded canonical JSON Schemas.
The Google service clients and emulator are written with the standard library too. Linux and Windows are
equal-priority supported platforms; macOS is excluded. If platform behavior differs or is unreliable,
core functionality must use a strategy that works on both platforms. Correctness, recovery, predictable
memory use and platform parity precede numeric performance targets.

## Multi-device operation

**Status:** Approved on 2026-11-27 (D-060) and being built in increments. This section designs the
response to D-056 to D-059 and applies D-061 to D-081.

- **Built:** storage that refuses writes (D-068, D-072), the device and log layout on local storage,
  causal metadata in Event records (D-064), reading other devices' logs (D-073), causal delivery with
  `ConcurrentChange` and `HistoryMissing` reporting (D-070, D-074), live state convergence (D-075), the
  generic file-change SSE transport at the file-system boundary (D-063), the change board source that
  reads the board into it (D-083), the Drive backend for the log folder (D-085), the Google service
  clients (D-079 to D-081), and the Google services
  emulator (D-078).
- **Not built:** the `Web` storage option and its settings file (D-076), sign-in for the Drive backend, writing this
  device's board entries, `internal/storage` consuming change events to wake Readers, and the
  `AuthorizationRequired` and `ChangeEventsUnavailable` errors.

Research:
[causal ordering and conflicts](../research/causal-ordering-and-conflicts.md) and
[cross-device notifications](../research/cross-device-notifications.md).

![Two devices each append only to their own folder in the owner's Drive folder, read the other's, and learn of each other's writes through the Firebase board](diagrams/two-device-flow.svg)

A step-by-step view of how the folders change as two devices exchange Events, marking which parts are
built and which are planned, is in [two-device-flow.html](diagrams/two-device-flow.html) (open it in a
browser).

### Configuration and identity (D-068)

- The public API names only where the log is stored: `WithStorage(Local{Directory})` or
  `WithStorage(Web{SettingsFile, DeviceStateDirectory})`. No provider appears in the public API.
  - `SettingsFile` is the same on every device of the log. Only the web backend reads it; it names the
    provider and everything that provider needs. For Google Drive: the log owner's Google account, whose
    Drive holds the master store, the Desktop-app OAuth client created in the owner's free Google Cloud
    project, and the owner's Firebase database URL and web API key (D-061, D-065, D-066).
  - **Settings file format (D-076):** JSON, the same file on every device:

    ```json
    {
      "provider": "google-drive",
      "owner": "<owner's Google account>",
      "oauth_client_file": "oauth-client.json",
      "sign_in_port": 8765
    }
    ```

    `oauth_client_file` is the Desktop-app OAuth client file downloaded from Google Cloud, relative to
    the settings file; the client secret stays in that one file, which is kept out of version control.
    `sign_in_port` is the loopback port the browser returns to, 8765 when omitted; sign-in fails with a
    clear error when the port is taken. The Firebase database URL and web API key join the file with
    change notifications.
  - `DeviceStateDirectory` is a directory on this device only, never shared, holding this device's
    identity, its one-process lock, its provider sign-in token, and the cached folder IDs. It must be on
    persistent storage; losing it makes the machine a new device.
- `Local{Directory}` keeps its state inside that directory and serves one device.
- A device generates a random device identity on first start and keeps it in its device state directory.

### Storage isolation (D-068)

- Everything about the web provider stays inside its backend, behind the file-system boundary in
  `internal/filesystem`: accounts, sign-in, sharing roles, test users, Firebase, the members list,
  membership requests, and the Drive trash. Nothing above that boundary knows of them.
- The core (the root package, `internal/storage`, `internal/record`, and the rest) knows only file
  operations, the standard errors `fs.ErrNotExist`, `fs.ErrExist`, and `fs.ErrPermission`, the boundary error
  `ErrAuthorizationRequired` (carrying a URL to open and a channel closed when authorization completes),
  generic file-change events, and a "change events unavailable" signal.
- Public errors name generic storage conditions, never a provider: `*AuthorizationRequired`, and the
  ChannelError kinds `AuthorizationRequired`, `WriteNotPermitted`, and `ChangeEventsUnavailable`. Local
  storage produces `WriteNotPermitted` for a directory it may not write, and never the others.
- **Storage that refuses writes** is specified under [Transactions](#transactions) (D-072). On Google
  Drive, a Viewer is such a device, and a device that cannot write creates no device folder and no board
  entry.
- Verified by the core's tests running unchanged against the local backend; a test that no core package
  imports a provider package is still to be written (acceptance WS-13).
- **Service clients (D-079):** each external service's HTTP client has its own internal package: the Drive
  v3 client in `internal/drive`, and the Firebase Authentication and Realtime Database client in
  `internal/firebase`, and Google sign-in (loopback OAuth with PKCE, code exchange, token refresh, and the
  Google ID token) in `internal/googleauth`, which both use: Drive for access tokens, Firebase for the ID
  token it exchanges (D-080). Each knows only its service's API, not eventlog's storage. The Drive backend behind
  the file-system boundary composes them, and each client is tested on its own against the emulator.
  These are provider packages: no core package imports them.
- **Official contracts (D-081):** the clients are written from Google's official API documentation, never
  from the emulator, and their tests point them at the emulator by changing only service addresses; where
  the emulator differs from an official contract, the emulator is corrected. The emulator's own tests use
  these clients for every request a correct client makes, and raw HTTP only for deliberately invalid ones.
  The emulator's own code stays standard library only.

### Google Drive provider

- Each device signs in with **its own** Google account, through Google OAuth with the restricted `drive`
  scope, approved in a browser, with the browser returning to the local file-system server (D-065). Every
  account must be listed as a test user while the OAuth app stays in Testing status.
- In Testing status, Google expires each device's authorization seven days after consent. The backend
  detects the expired sign-in and asks for re-approval; publishing the app later requires Google's
  restricted-scope verification with a yearly security assessment.
- Access is controlled by Drive sharing (D-065):
  - The owner shares the folder: Editors read and write; Viewers can replay and tail but not write.
  - A device whose account cannot see the owner's folder is rejected at start with a clear "not shared"
    error. Only the owner's devices may create the folder.
- **Every file is handed to the owner (D-069).** Drive makes the creating account a file's owner. Right
  after a device creates a file, its Drive backend offers ownership to the owner account by setting
  `pendingOwner` on the owner's permission inherited from the folder. The Drive backend of every device
  signed in as the owner accepts pending offers (`role: owner`, `transferOwnership`) when a file-change
  event names a new file and at its start. Once accepted, the file uses the owner's storage, the writing
  account keeps write access and can no longer trash or delete it, and deleting that account no longer
  removes it. Until an owner's device is online to accept, the file stays owned by the writing account.
  Research: [drive access model](../research/drive-access-model.md).

### Storage layout

- Every backend uses a folder with the fixed name `eventlog` (D-062). On Drive it is found by tag and
  ownership, not by ID: an `appProperties` tag marking it as eventlog's root, owned by the configured owner
  account, with the oldest winning if two were created at once (D-065). Found IDs are cached in the device
  state directory, so later starts cost one lookup instead of a search. Locally the folder is
  `<Directory>/eventlog`, beside the device state folder `<Directory>/device`.
- The folder holds `log.json` with a permanent log identity generated once, so a log keeps its identity
  across backends (D-062).
- **Duplicate names on Drive (D-077):** Drive has no exclusive create, so two devices starting together
  may each create `log.json`, `devices`, or another shared name in one folder. The Drive backend uses the
  oldest by creation time, then file ID, and ignores later duplicates, as for the `eventlog` folder
  (D-065). A device whose create lost reads the winner instead, so every device uses one log identity.
- With Google Drive, the Drive backend keeps no local files other than the device state directory. Every
  manifest, index, segment, and temporary file of compaction or recovery is a Drive file in the owner's
  folder.
- Each device writes only its own log under `devices/{deviceID}/` (manifest, index, segments), in the
  single-writer format. No file has two writers, so storage without append or compare-and-swap stays safe.
- On Drive, an append re-uploads the segment, so Drive segments are small (1 MiB), and every upload is
  durable when it returns.

### Drive backend (D-085)

`internal/drivebackend` implements the file-system boundary's `Backend` for the `eventlog` folder on Drive.
The store opens it as its log folder (`storage.OpenFolders`), with the device state folder, its identity,
and its one-process lock on the local OS backend, so the Drive backend takes no locks.

- **Folder.** Found by tag and owner, the oldest winning; only the owner's devices create it; any other
  account that cannot see it is rejected at start with a "not shared" error (D-065). The found ID is cached
  in the device state directory and checked with one call at the next start.
- **Names.** Paths resolve to Drive file IDs one name at a time, the oldest untrashed file winning when a
  name is duplicated (D-077). IDs are kept for the life of the process: storage never reuses a file name,
  and an ID whose file another device trashed still reads, so reads in progress finish (D-067).
- **Exclusive create and lost races.** Drive has no exclusive create, so a create is followed by a lookup
  of the name. When an older file with the name exists, another device won: this device trashes its own
  file and reports `fs.ErrExist`, and for a replace of a missing file too, rather than overwrite the
  winner. Storage then reads the winner, so two devices starting together use one `log.json` (D-077).
- **Writes.** Appends and truncates re-upload the whole file, which is why Drive segments are small;
  every upload is durable when it returns, so sync does nothing more. Replace uploads a new revision of the
  existing file, which readers see whole or not at all. The backend keeps the current bytes of files it
  wrote, since each has one writer, and downloads the files of other devices.
- **Rename.** Without a target it renames the file. Over an existing target, which Drive cannot do
  atomically, it uploads the source's content as the target's new revision and then trashes the source,
  so readers never find the target missing.
- **Remove** moves the file to the Drive trash (D-067).
- **Errors.** Drive's 404 is `fs.ErrNotExist` and 403 other than a rate limit is `fs.ErrPermission`, so a
  Viewer is storage that refuses writes (D-072) and creates no device folder.
- **Ownership handover (D-069).** A device not signed in as the owner offers each file and folder it
  creates to the owner right after creating it; the owner's devices accept every pending offer at start.
  Accepting when a change event names a new file comes with the board writer.
- **Not yet:** sign-in and its expiry (the backend takes a signed-in Drive client), the board writer, and
  the `Web` storage option that wires these together.

### Causal metadata (D-064)

- Each Event record adds the writing device's identity, the Channel's version vector (for each device that
  has written to the Channel, how many of its Channel occurrences this writer had delivered), and a hybrid
  logical clock timestamp. Vectors are scoped per Channel.
- The v1 record format is changed in place; no released log exists. Event records carry `device_id`,
  `vector` (device identity to count, at least 1 each), and `hlc` (`wall_ms`, milliseconds since the Unix
  epoch, and `logical`, a counter), all required by the Event schema.
- The clock is a hybrid logical clock (`internal/causal`): a reading is the wall clock when it has moved
  past the last reading, otherwise the last reading with its counter advanced, so readings strictly
  increase even when the wall clock steps back. On restart it continues after the last reading in the
  device's own log.
- The writing device's own entry counts its occurrences of that Channel, this one included; the store keeps
  these counts per Channel and recovery rebuilds them from the device's own log. Recovery fails closed
  when an occurrence of the device's own log names another device, counts other than exactly one more
  than the previous occurrence of its Channel, or has a clock reading not after the previous one.
- Entries for other devices are added as their occurrences are delivered: an occurrence's vector counts,
  for each other device, how many of its occurrences of the Channel this device had delivered when it was
  written. The store keeps these counts per Channel and recovery rebuilds them from the device's own log.
- Delivering another device's occurrence moves the clock past its reading, so an occurrence written
  knowing of another always has the greater reading.

### Change notifications (D-063)

- Notifications are generic file-change events of the file-system layer. Nothing above `internal/storage`
  knows of them.
- The Google Drive backend keeps a "latest position per device" board in Firebase Realtime Database:
  `/eventlog/{logID}/devices/{uid}/{deviceID} = {"path": "...", "size": N}` (D-066). Each device writes only its own
  record, after its own successful Drive writes, at most once per file per second.
- Every device streams `/eventlog/{logID}/devices` with server-sent events, over one outbound connection. The
  stream starts with the current board, which gives a catch-up on connect, then delivers each change.
- The file-system server forwards board changes as file-change events on its `/events` SSE stream to
  `internal/storage`, which wakes the affected Channel Readers. A Reader expecting size N retries its read
  briefly if Drive does not yet show N.
- Authentication: the Google ID token from each device's sign-in is exchanged through Firebase
  Authentication (`accounts:signInWithIdp`, `providerId=google.com`) for a Firebase ID token and refresh
  token; database requests pass it as `auth=`, and security rules restrict the board to the accounts the
  owner allows.
- The board holds no data of value. If Firebase is unavailable or switched off for exceeding the free plan,
  devices still commit, and see each other's changes at their next start.
- The OS backend has no other writers and sends no change events.
- **Change board source (D-083):** `internal/changeboard` reads the board. Its `Source` implements the
  file-system boundary's `ChangeEventSource`: each stream fetches a current Firebase ID token, opens the
  board's SSE stream, and turns every entry the stream's puts and patches write into a `ChangeEvent`,
  the current board first. Entries are written whole, so a write below an entry yields nothing; deleted
  and malformed entries (an invalid path or a negative size) are skipped, since the board holds hints
  only. A database that refuses the stream is reported as `ErrChangeEventsUnavailable`. The stream ends
  on cancel, a dropped connection, an expired token, or a rules change, and the caller reconnects.
  `filesystem.WithChangeEvents(backend, source)` gives a backend that capability; the Drive backend
  will compose its file operations with the board this way.

### Delivery, conflicts, and remote changes

- **Causal delivery:** a Channel's Reader delivers a remote occurrence only once every occurrence in its
  version vector has been delivered. Unrelated occurrences are not delayed. The Reader merges this
  device's log with every other device's; among ready occurrences the earliest clock reading goes first,
  with device identity breaking ties, so replaying the same history gives the same order on every device.
  The Reader waits for a commit or a refresh of other devices' logs, never polling.
- **Conflicts:** an occurrence of a logical Event whose vector is concurrent with that Event's current state
  is reported on the Channel's error stream with the ChannelError kind `ConcurrentChange` (D-074), naming
  both occurrences, the one holding the current state first. The current state is the greatest hybrid
  logical clock timestamp, with device identity as the tie-break; an occurrence written knowing of the
  current state replaces it. Conflicts are informational: they neither reject nor pause.
- **Remote changes and live state (D-059, D-075):** the Reader records each delivered occurrence that
  becomes an Event's current state, from any device, and the Channel's current fields: those of the
  delivered occurrence with the greatest clock reading. The Channel's transaction processor applies them
  to the live instances between batches, and before a batch when they changed before it, writing only the
  selected fields whose values differ, never an identity field, and persisting nothing; an Event first prepared after its current
  state is known takes it in place of its constructor values. A current state that is an older occurrence
  of this device than the last one the processor committed for that instance is skipped, since the live
  instance already holds the later local change.
- **Reading other devices' logs (D-073):** at open, and when refreshed, a device opens every other
  device's folder under `devices/` read-only, including on a device that may not write. Each is recovered
  like the device's own log but repairs nothing: an incomplete trailing transaction is not yet committed,
  and every occurrence must name that device, count exactly one more of its occurrences of the Channel,
  and follow its previous clock reading. A refresh reads only the bytes appended since the last one; when
  that device's manifest has changed, as after its compaction, or a file it named is gone, the device's
  log is read again from its manifest.
- **Positions in other devices' logs (D-067, D-073):** a device's place in another device's log for a
  Channel is that device's count of its occurrences of the Channel, its own entry in the version vector.
  Counts are stable across compaction, which copies records unchanged; sequence numbers locate records
  inside the store and check their integrity.
- **Damaged logs of other devices (D-073):** another device's log never stops this device from opening. Its
  valid history up to the first damaged transaction, missing file, or record failing the checks above is
  kept; everything from there on is treated as missing history (D-070) until a refresh finds it readable
  again. This device's own log still fails closed. Missing history is detected when a log is read and
  reported on the affected Channels by causal delivery.
- **Testing web storage:** every web-storage test and benchmark runs the production code against
  `internal/googletest`, an in-process emulator of Google's OAuth, Drive v3, Firebase Authentication, and
  Realtime Database services, including its server-sent event streams, serving Google's own paths, with
  only the service addresses changed. It models Drive's observed
  behaviour (docs/research/drive-access-model.md), keeps its files on a real file system, and counts
  calls and bytes per account. No automated run calls real Google services.
- **Order and rules testing (D-078):** the emulator's Firebase part is built first; the Drive backend and
  Firebase change notifications then come together, so the boundary's change-event stream arrives with
  its first producer. The emulator models the Firebase security rules in Go, as it does Drive; the
  published rules text is checked in the manual run with real accounts rather than in Google's Firebase
  emulator, so CI needs no Java or Firebase CLI.
- **Compaction on Drive (D-067):** compaction keeps its trigger and protocol, building the merged segment as
  a Drive file and removing replaced segments as it does today. The Drive backend carries out `Remove` by
  moving the file to the Drive trash, so reads already in progress on other devices can finish; Drive
  empties the trash after 30 days. The Google Drive API v3 contract states that other users with
  access can continue reading a trashed file by ID until it is permanently deleted; see the
  [Drive access research](../research/drive-access-model.md#trashed-file-read-access).
- **Missing history (D-070):** when a file another device's manifest names, or that device's manifest
  itself, is reported missing (`fs.ErrNotExist`), each affected Channel reports one ChannelError of a new
  kind `HistoryMissing`, naming the device and the missing sequence range. A Channel is affected when it
  has delivered occurrences of that device or holds an occurrence waiting on more of them; which Channels
  the missing records belonged to cannot be known. Occurrences that depend on the
  missing ones stay held, so causal order is never broken; unrelated occurrences keep flowing. If the files
  return, for example restored from the trash, a file-change event wakes the Reader and delivery resumes in
  order. With D-069 this arises only for a file removed before an owner's device accepted it, or removed by
  the owner. A file of this device's own log that is missing remains `ReaderFailed`.

### Sign-in, Firebase access, and free-plan bounds (D-066)

Approved on 2026-11-27; these settle the open points of this design.

1. **Firebase project details.** The web settings file names the owner's Firebase database URL and web API
   key, copied from the Firebase console (D-068). Neither can be derived: the database URL depends on
   the database's region, and the web API key is not in the OAuth client file. The web API key identifies
   the project and is not a secret. The Firebase project is the owner's, in the same Google Cloud project as
   the OAuth client, because Firebase Authentication accepts Google ID tokens from that project's clients.
   Like the Drive folder, it exists once, under the owner's account. Other accounts never sign up for
   Firebase or create anything: eventlog exchanges each device's Google sign-in for a token from the owner's
   project, which records the account there automatically.
2. **Security rules.** The rules are fixed and installed once by the owner, pasted from eventlog's
   documentation into the Firebase console, with the owner's email filled in; they never change as the folder
   is shared with more people. Access to the board follows the Drive folder's sharing, as access to the data
   does:
   - **Members list:** `/eventlog/{logID}/members/{emailKey} = "writer" | "reader"`, where `emailKey` is the
     lowercased email with `.` replaced by `,` (keys cannot hold `.`). Drive Editors and the owner are
     writers; Viewers are readers. Only the owner's account may write this list.
   - **Sync from Drive:** an owner's device reads the folder's Drive permissions and rewrites the members
     list at its start and whenever a membership request arrives. Nobody maintains the list by hand.
   - **Membership requests:** a device whose account Drive admits but the members list does not yet name
     writes `/eventlog/{logID}/requests/{emailKey}`, the only place a non-member may write, and only under its
     own key. Owner devices stream the requests and re-sync from Drive on each one, so a newly shared account
     gets live notifications as soon as an owner's device is online, without polling. Until then the device
     works without live notifications and reports `ChangeEventsUnavailable` (D-068).
   - **Board:** `/eventlog/{logID}/devices/{uid}/{deviceID}`, where `uid` is the signed-in Firebase user.
     Writers may write only under their own `uid`; writers and readers may read the board; anyone else is
     refused.
   - **Named people only (D-071):** the folder must be shared with each person by email address. Sharing
     through a Google Group, a domain, or "anyone with the link" cannot be mapped to the members list
     (resolving group membership needs paid Workspace administration). Such accounts can still read, and
     write if they are Editors, but their devices get no live notifications: they report
     `ChangeEventsUnavailable`, whose cause, provided by the Drive backend, says the folder must be shared
     with the account by email address.
   - **Revocation:** when the owner stops sharing the folder, Drive refuses the data at once; the members
     list drops the account at an owner's device's next sync. Until then the account can only see positions.
   - Sign-in itself is also limited by the project's test-user list while the OAuth app is in Testing, so
     the owner both adds each account as a test user and shares the folder with it.
3. **Sign-in and re-approval.**
   - First start: when the device has no valid sign-in, `PrepareLog` returns an `*AuthorizationRequired` error (D-068) with
     `URL` (the local file-system server's sign-in address, which redirects to Google) and `Completed`, a
     channel closed when the sign-in finishes. The application shows the URL, waits on `Completed`, and calls
     `PrepareLog` again. No polling, and no new public function.
   - While running: when Google expires the sign-in after seven days, each Channel reports one ChannelError
     of the kind `AuthorizationRequired`, whose `Cause` is the `*AuthorizationRequired` error. Transactions sent while
     signed out are rejected with that kind under the prefix rule; Readers wait and resume by themselves
     once sign-in completes.
   - A device without a local browser: Google's device flow for limited-input devices does not allow the
     `drive` scope, so the loopback sign-in stays. The user forwards the port from a machine with a browser
     (`ssh -L 8765:127.0.0.1:8765 <device>`) and opens the URL there; this is documented, not coded.
4. **Free-plan bounds.** Accepted as limits, documented with a budget:
   - At most 100 devices online at once, one stream each; a device beyond that has no live notifications.
   - Downloads: each board change reaches every online device, about 200 bytes each. With N devices each
     writing continuously, coalesced to once per second, that is about N² × 200 bytes per second, so 10 GB a
     month allows about 5 devices writing nonstop, or many more writing in bursts.
   - Over either limit, or when Firebase is switched off for the month, devices keep committing and see each
     other's changes at their next start. Each Channel reports this once with a new ChannelError kind
     `ChangeEventsUnavailable`, so the loss of live updates is not silent.

## Open items

- Numeric performance and memory targets, to be proposed only after representative baselines are
  measured with the protocol in [benchmarks.md](benchmarks.md).

Numeric queue, retry, and buffer parameters are internal implementation/test policy (see
[Implementation notes](#implementation-notes)).
