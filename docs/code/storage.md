# Code notes: `storage`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## causal_test.go

### `persistedEvents`

persistedEvents decodes the Event records of the device's active segment.

### `TestEventsCarryCausalMetadata`

Every Event occurrence names the writing device, carries the Channel's version vector, counted per Channel, and a strictly increasing hybrid logical clock reading.

### `TestCausalStateSurvivesRestart`

After a restart the vector counts continue per Channel and the clock keeps increasing, even when the wall clock has been set back.

### `rewriteEvents`

rewriteEvents rewrites the Event records of a segment through change and recomputes each commit's checksum, so only the causal fields are wrong.

### `TestRecoveryRejectsInconsistentCausalMetadata`

Recovery fails closed when this device's own occurrences carry causal metadata it cannot have written.

## compaction.go

### `compaction`

compaction consolidates every finalized segment into one replacement segment. Records are copied byte-for-byte, so every sequence, transaction, and checksum is preserved; compaction never removes history.

Protocol: build a temporary file, sync, validate it, rename it into place, create a fresh active segment, and atomically switch the manifest to a new generation. A crash before the manifest switch leaves the old generation authoritative and the new files as orphans; a crash after it leaves the old files as orphans. Recovery cleans orphans only after the manifest's segments validate.

Compaction runs right after a rotation, while the active segment is empty. The empty active segment is reissued with the next ID so manifest segment IDs stay ascending in sequence order.

### `(*compaction).consolidate`

consolidate concatenates the source segments into path and returns each source's byte offset within the result and the total size.

### `(*compaction).firstSequenceOf`

firstSequenceOf returns the first global sequence stored in a segment by decoding its first record.

## delivered_test.go

### `sharedEvents`

sharedEvents decodes the Event records of a device's active segment on a shared log.

### `TestDeliveredOccurrencesAreCounted`

Occurrences of other devices that this device delivered are counted in the version vectors of its later occurrences of the Channel, its clock readings come after theirs even when its wall clock is behind, and both survive a restart.

## index.go

### `Occurrence`

Occurrence is the derived location of one committed Event occurrence.

### In `Occurrence`

ChannelFields is the canonical JSON of the Channel's fields when the occurrence was written, as in its last Channel record.

### `channelSnapshot`

channelSnapshot is the latest persisted state of a logical Channel; fields is the canonical JSON of its field map.

### `index`

index is the in-memory derived index: every committed occurrence in global sequence order, per-Channel occurrence lists, and the latest Channel snapshots. It is rebuilt from the segments on every start.

### `(*index).historyTypes`

historyTypes returns the distinct Event types in a Channel's committed history, in first-occurrence order.

### `(*index).relocate`

relocate repoints occurrences in compacted source segments at their place in the replacement segment.

### `(*index).persisted`

persisted returns the generation-bound persisted form of the index.

## indexfile.go

### `indexFile`

indexFile is the persisted, generation-bound form of the derived index. It is never authoritative: recovery rebuilds the index from validated segments and replaces this file whenever it is missing, stale, or inconsistent.

### `indexFile.write`

write atomically replaces the stored index file.

### `indexFile.reconcile`

reconcile replaces the stored index file when it differs from f and reports whether it did.

## layout.go

### `const deviceFileName, lockFileName, logFileName, devicesDirName, identityFormatVersion, localDeviceStateDir, localLogDir`

Storage layout (D-060, D-062). A store works with two folders. The device state folder belongs to this device only and is never shared:

```text
device.json                this device's identity
lock                       this device's one-process lock
```

The log folder is the log, which every device of the log shares, each writing only its own folder under devices:

```text
log.json                   the log's permanent identity
devices/{deviceID}/...     one device's manifest, index, segments
```

A Local directory holds both, as device/ and eventlog/.

### `logIdentity`

logIdentity is the content of log.json: generated once, it identifies the log on every backend it is stored in.

### `deviceIdentity`

deviceIdentity is the content of device.json: generated on a device's first start and kept in its device state.

### `deviceLogDir`

deviceLogDir returns the folder of a device's log, relative to the log folder.

### `readIdentity`

readIdentity reads an identity file, reporting fs.ErrNotExist when it is absent and failing closed on anything else unexpected.

### `ensureIdentity`

ensureIdentity returns the identity in name, generating and writing a new one when the file does not exist yet. When the write reports `fs.ErrExist`, another device created the file first: on Google Drive, which has no exclusive create, a lost create of a shared name reports that rather than overwrite the winner ([drivebackend.md](drivebackend.md#backendreplace)), and ensureIdentity reads the winner's identity instead, so every device uses one log identity (D-077).

## layout_test.go

### `TestLayoutCreatesIdentitiesOnce`

The first start creates the device state folder with the device's identity and lock, and the eventlog folder with the log's identity and this device's log; later starts keep both identities.

### `TestLostDeviceStateMakesANewDevice`

Losing the device state makes the machine a new device with its own log folder; the log's identity and the earlier device's log are untouched.

### `TestCorruptIdentityFailsClosed`

An unreadable identity fails closed rather than replacing the identity.

## manifest.go

### `manifest`

manifest identifies the authoritative segment set of the current generation. The last listed segment is the active, writable segment.

### `readManifest`

readManifest returns the manifest, fs.ErrNotExist when absent, or a validation error when present but unusable.

### `writeManifest`

writeManifest atomically replaces the manifest: write temporary, sync, rename.

## otherdevices.go

### `otherLog`

otherLog is another device's log, read but never written (D-073). Its state is a tolerant recovery of the log, extended by later refreshes.

### In `otherLog`

state is the log as last read; nil until a read succeeds.

err is why the last refresh could not read the log at all, such as an I/O error; the previous state is dropped, so nothing stale is served.

### `(*Store).Refresh`

Refresh opens the logs of devices that have appeared under the log folder and reads what every other device has appended since the last refresh, then wakes the callers waiting on Changed. Damage in another device's log is recorded, never returned (D-073); the error reports only that the devices could not be listed.

### `(*Store).Devices`

Devices returns the other devices whose logs this store reads.

### `(*Store).DeviceHistory`

DeviceHistory reports how much of another device's log is readable: nil when all of it is; otherwise why not, and the first sequence of its history that is missing (D-070, D-073).

### `(*Store).DeviceOccurrences`

DeviceOccurrences returns up to limit consecutive occurrences of a Channel in another device's log, with their record bytes (without newlines), starting after that device's first position occurrences of the Channel. The position is that device's count of its occurrences of the Channel, its entry in the version vector, so it stays valid when that device compacts its log (D-073). A file gone since the last read, as after compaction, is found by reading the device's log again once. An empty result means there are no more readable occurrences yet.

### `(*otherLog).refresh`

refresh reads what the device appended since the last read. When the device's manifest only adds to what was read, it reads just the new bytes; otherwise, as after the device compacted or after damage, it reads the whole log again.

### `(*recovery).extends`

extends reports whether manifest m only adds segments to the manifest r read, in the same generation, so reading can continue where it stopped.

### `(*recovery).extend`

extend continues a tolerant recovery after the bytes it has read: the rest of the segment it read last, then each segment m adds. Any damage or unexpected state returns an error, after which the caller reads the whole log again.

## otherdevices_test.go

### `sharedLog`

sharedLog serves one directory holding the device state folders of several test devices and one shared log folder, as Web storage will, through the real file-system server and client.

### `countingBackend`

countingBackend records the reads of segment files, to show what a refresh reads.

### `(*sharedLog).restart`

restart serves the directory afresh, so the previous server releases its open files, which Windows needs before they are removed.

### `(*sharedLog).device`

device opens a device with its own state folder, named name, on the shared log.

### `(*sharedLog).logDir`

logDir returns the operating-system path of a device's log folder.

### `TestDevicesReadEachOthersLogs`

Each device reads the other's log, by Channel and position, sees what was appended after a refresh, and finds devices that appear later.

### `TestRefreshReadsOnlyNewBytes`

A refresh reads only the bytes appended since the last read, continuing into segments the other device has rotated to.

### `TestOtherDevicePositionsSurviveCompaction`

Positions stay valid when the other device compacts its log: the files read before are gone, and the log is read again from its manifest.

### `TestOtherDeviceIncompleteTransactionIsNotCommitted`

An incomplete transaction at the end of another device's log is not yet committed, and its file is left untouched.

### `TestOtherDeviceDamageKeepsReadablePrefix`

Damage in another device's log never stops a device from opening. The readable prefix is kept, the rest is missing from the damaged transaction on, and a refresh that finds the log readable again restores it.

### In `TestOtherDeviceDamageKeepsReadablePrefix`

Lines of a's segment: Channel, Event "kept", commit; Event "damaged", commit; Event "after", commit. The damaged transaction starts at sequence 4.

### `TestReadOnlyDeviceReadsOtherDevices`

A device that may not write, and so has no log of its own, still reads every other device's log.

## permission_test.go

### `refusingBackend`

refusingBackend is storage that refuses every write with fs.ErrPermission while refuse is set, as a read-only directory or a Drive Viewer does.

### `openRefusingStore`

openRefusingStore opens the store in dir over a refusingBackend, through the real file-system server and client.

### `snapshotFiles`

snapshotFiles returns every file under dir with its contents.

### `TestReadOnlyStorageOpensForReading`

Storage that refuses writes opens read-only: committed history is readable, appends fail with the permission error, and nothing is written.

### `TestReadOnlyStorageLeavesIncompleteTransaction`

Read-only storage ignores an incomplete trailing transaction instead of truncating it.

### `TestReadOnlyFreshStorageIsEmpty`

Fresh storage that refuses writes opens as an empty log and creates nothing.

### `TestWriteRefusedWhileRunning`

A write refused while running fails the append and every later one, even if the storage would permit writes again; committed history stays readable.

### `TestReadOnlyDirectory`

Storage the operating system does not let this process write opens read-only. Every file is made read-only, and on Unix every directory too. Windows keeps its directories writable: there a directory's read-only attribute does not stop creating files in it, and Go's os.Chmod sets only that attribute. Read-only files are enough, because the ownership lock file can then not be opened for writing. Skipped for root, whom permissions do not stop.

## recovery.go

### `errCorruptStorage`

errCorruptStorage marks authoritative storage that cannot be recovered without guessing. Recovery fails closed rather than skipping data.

### `recovery`

recovery rebuilds the store's state from the storage directory: it validates the manifest, every segment, transaction, and sequence; truncates an incomplete trailing transaction; rebuilds the derived index; and only then cleans orphaned artifacts. A read-only recovery writes nothing: it ignores an incomplete trailing transaction instead of truncating it, and keeps a rebuilt manifest and index in memory only. A tolerant recovery reads another device's log (D-073): it is read-only, and damage ends the log's readable history instead of failing.

### In `recovery`

device is the identity of the device whose log this is; every Event occurrence in it must name it.

empty marks fresh storage opened read-only: no manifest or segment exists, and none may be created.

vectors and lastHLC are the device's causal state at the end of its log: per Channel, the version vector of its last occurrence, which counts its own occurrences and those of other devices it had delivered; and its last clock reading.

limit ends reading at a position, set when a tolerant first pass found damage there.

damage says why the readable history ends early, and damagedFrom is the first sequence not readable; damage is nil when the log reads to its end.

current is the manifest position of the segment being read; committedEnd is the position just after the last commit indexed; failedAt is where a failed read found damage.

### `logPosition`

logPosition is a byte offset in the segment at a manifest position.

### `newOtherDeviceRecovery`

newOtherDeviceRecovery returns a tolerant recovery of another device's log.

### `(*recovery).resolveManifest`

resolveManifest returns the authoritative manifest. A fresh directory gets a new generation. A missing or unreadable manifest is reconstructed only when the segment files form exactly one unambiguous contiguous history.

### `(*recovery).readablePrefix`

readablePrefix reads the log again up to where this tolerant pass found damage, so a transaction only partly indexed before the damage is left out, and records the damage (D-073).

### `freshManifest`

freshManifest is the first manifest of a new log: one empty segment.

### `emptyRecovery`

emptyRecovery is the recovered state of a log that does not exist and may not be created.

### `(*recovery).checkUnambiguousChain`

checkUnambiguousChain verifies that the segment files, in ID order, form one contiguous global sequence from 1. Overlapping generations (for example the sources and output of an interrupted compaction) are ambiguous.

### `(*recovery).recoverSegment`

recoverSegment validates the segment at manifest position i and indexes its committed occurrences. Only the last (active) segment may end with an incomplete transaction, which is truncated from its start. On damage it records in failedAt where the readable history ends.

### `(*recovery).indexSegment`

indexSegment applies the semantic checks the stream validator does not: valid UTF-8, value ranges, Channel references, and Channel type stability. data contains only complete, committed transactions, and starts at byte offset base of the segment. After each commit it advances committedEnd.

### `(*recovery).checkCausal`

checkCausal verifies an occurrence of this device's own log against the causal state so far, then advances it: the occurrence names this device, its vector counts exactly one more of this device's occurrences of the Channel, and its clock reading follows the previous one (D-064).

### `canonicalRecordFields`

canonicalRecordFields re-encodes decoded fields in the same canonical form AppendTransaction uses, so persisted and live Channel snapshots compare equal.

### `(*recovery).cleanOrphans`

cleanOrphans removes temporary files and segments outside the manifest. It runs only after every manifest segment has validated.

## segment.go

### `segment`

segment is one authoritative segment file of the current generation. path is storage-relative. refs counts reads in progress; a retired segment is deleted once its last read finishes. The store's mutex guards every field.

## store.go

### Package `storage`

Package storage owns eventlog's authoritative append log on the local filesystem: segments, manifest, the derived index, transaction writing, durability policy, recovery, and compaction.

### `segmentPath`

segmentPath returns the path of a segment, relative to its device's log.

### `Options`

Options are internal storage policy values, not public configuration.

### In `Options`

Now reads the wall clock for hybrid logical clock timestamps; nil means time.Now. Tests set it to step the clock.

### `DefaultOptions`

DefaultOptions returns the production storage policy.

### `ChannelWrite`

ChannelWrite names the Channel a transaction belongs to.

### `OccurrenceWrite`

OccurrenceWrite is one Event occurrence with the Channel fields it was made with.

### `Store`

Store is this device's open append log in one storage. It is safe for concurrent use.

### In `Store`

state is this device's state folder, log the shared log folder, and files this device's own folder in it.

device is this device's identity, recorded with every Event occurrence.

others are the other devices' logs, read but never written (D-073).

clock stamps each Event occurrence with a hybrid logical clock reading.

vectors holds, per Channel, the version vector of this device's next occurrence before its own entry is advanced: how many occurrences of the Channel this device has written, and how many of each other device's it has delivered.

wake is closed and replaced when this device commits or a refresh reads other devices' logs.

writeRefusal is the permission error of storage that refuses this device's writes, found at open or by a later write; nil while writes are permitted.

locked records whether this store holds the ownership lock; a store opened read-only does not.

pendingDeletes holds retired segment paths whose removal failed, for example because another process briefly held them open on Windows.

### `Open`

Open creates or recovers the storage directory, laid out as described in layout.go, and returns this device's store, ready for appends. It starts the store's file-system server over the local operating system. Recovery validates every segment and fails closed on anything ambiguous or corrupt.

### `openLocal`

openLocal opens the store of a Local directory served at root, which holds the device state folder and the log folder side by side.

### `OpenFolders`

OpenFolders opens this device's store on a device state folder and a log folder served by file-system clients, which several devices may share. It recovers this device's log in the log folder, creating the log's and this device's identities on first use, and opens every other device's log read-only. When the storage refuses a write that opening needs (fs.ErrPermission), it opens again read-only: nothing is written, the ownership lock is not taken, recovery repairs nothing, and every append fails with that permission error.

### `openReadOnly`

openReadOnly opens this device's log without writing. Storage where this device has no identity yet holds no log of it: its own log is empty.

### `(*Store).WriteRefusal`

WriteRefusal returns the permission error of storage that refuses this device's writes, or nil while writes are permitted.

### `(*Store).AppendTransaction`

AppendTransaction atomically appends one transaction of a Channel's Event occurrences. Each occurrence is preceded by a Channel record when the Channel is new or its fields differ from the last Channel record written. Validation failures write nothing.

### In `(*Store).AppendTransaction`

Storage refused the write without changing anything; later appends fail the same way without trying.

### `(*Store).rollbackLocked`

rollbackLocked removes a partially written transaction so later appends never follow garbage. If truncation also fails the store stops accepting writes; recovery on the next start discards the incomplete transaction.

### `(*Store).rotateLocked`

rotateLocked finalizes the active segment at a transaction boundary, creates the next segment, and publishes it in the manifest. It may then compact.

### `(*Store).compactLocked`

compactLocked consolidates the finalized segments into one replacement and switches the store to the new generation. Sources still being read are deleted when their last read finishes.

### `(*Store).runSyncLoop`

runSyncLoop applies the periodic durability policy, persists the derived index when it changed, and retries failed segment deletions.

### `(*Store).Committed`

Committed returns how many occurrences of a Channel this device has committed: its own entry in the Channel's version vector.

### `(*Store).Device`

Device returns this device's identity.

### `(*Store).Changed`

Changed returns a channel closed on the next commit of this device and the next refresh of other devices' logs; callers take it before reading and read again after it closes.

### `(*Store).changedLocked`

changedLocked wakes the callers waiting on Changed.

### `(*Store).Delivered`

Delivered records that this device delivered occurrence count of a Channel from another device's log, with clock reading at: later occurrences this device writes to the Channel count it in their version vectors, and their clock readings come after it (D-064).

### `maxReadSpan`

maxReadSpan bounds the bytes one batched occurrence read fetches.

### `(*Store).ReadOccurrences`

ReadOccurrences returns up to limit consecutive committed occurrences of a Channel starting at position, with their record bytes (without newlines). The batch stays within one segment and maxReadSpan bytes, so it is fetched with a single ranged read. The segment is pinned so compaction cannot delete it mid-read. An empty result means there is no occurrence at position yet.

### `collectBatch`

collectBatch returns up to limit consecutive occurrences of a Channel in x from position, all in one segment and within maxReadSpan bytes.

### `readFrames`

readFrames fetches a batch from collectBatch with one ranged read and splits it into record frames, without newlines.

### `(*Store).removeRetiredLocked`

removeRetiredLocked deletes a retired segment, queueing it for retry when removal fails. A leftover file is never authoritative: it is outside the manifest, and recovery removes such orphans after validation.

### `(*Store).ChannelHistoryTypes`

ChannelHistoryTypes returns the distinct Event types in a Channel's committed history, in first-occurrence order.

### `(*Store).Close`

Close stops background work and releases files. The production runtime is process-lifetime scoped and never closes its store; tests do.

## store_bench_test.go

### Before `benchmarkOccurrence`

Smoke benchmarks for the storage layer (docs/project/benchmarks.md). Each checks the correctness of its workload; no numeric targets are approved (D-040).

### `benchmarkHistory`

benchmarkHistory writes size single-occurrence transactions to a new store in dir and closes it.

### `BenchmarkCommitSingleTransaction`

Commit single-occurrence transactions (1 KiB payload) to an existing Channel. Commits are not synced individually; the store's periodic sync is the durability boundary.

### `BenchmarkLoadMetadata`

Load the valid manifest and derived index of a closed store with 1,000 committed occurrences.

### `BenchmarkRecoverHistory`

B-T03 / B-M06: recover a history of committed transactions at startup.

## store_test.go

### `appendTestOccurrence`

appendTestOccurrence appends a one-occurrence transaction and returns the Event record's global sequence.

### `storeSummary`

storeSummary captures recovered state for equality comparisons.

### `TestSegmentStoreAppendAndRecover`

Appends commit atomically with a new Channel record, sequences are global, and restart recovers them.

### `TestSegmentStoreValidationFailureWritesNothing`

One invalid occurrence fails the whole transaction before anything is written.

### `TestRecoveryTruncatesIncompleteTrailingTransaction`

An incomplete trailing transaction is discarded from its beginning, repeatedly and identically.

### `TestRecoveryFailsClosedOnCorruption`

Complete malformed or corrupt records fail closed.

### `TestRecoveryRebuildsDerivedIndex`

The derived index is rebuilt from the authoritative segments whenever it is missing, stale, or wrong.

### `TestOpenInitializesMissingStorage`

Missing storage is created on open; manifest and first segment exist.

### `TestStorageLockIsExclusive`

One store holds the storage lock; a second open of the same storage is refused until the first closes.

### `TestSegmentRotationKeepsGlobalSequence`

Segments rotate at transaction boundaries and sequences stay global.

### `TestMissingManifestRecovery`

A missing manifest is rebuilt only from an unambiguous segment chain.

### In `TestMissingManifestRecovery`

Add an overlapping copy, as an interrupted compaction would leave.

### `TestCompactionPreservesHistory`

Compaction consolidates finalized segments, preserves every record and sequence byte-for-byte, and survives restart.

### `TestCompactionRespectsReaderPins`

Readers pin segments: a retired segment is deleted only after release.

### `TestRecoveryCleansOrphans`

Orphans and temporary files are cleaned after validation.

### `TestConcurrentAppends`

Concurrent appends keep transactions atomic and sequences gap-free.

### `TestMultiOccurrenceTransactionRecovers`

A multi-occurrence transaction recovers with every occurrence, and a Channel record is written only where the Channel snapshot changed.

### In `TestMultiOccurrenceTransactionRecovers`

Channel, Event, Event, Channel, Event, Commit

### `persistedChannelFields`

persistedChannelFields returns the latest persisted Channel fields JSON.

### `diskPath`

diskPath returns the operating-system path of a path relative to the log folder of the device whose state is in dir.

### `deviceLogPath`

deviceLogPath returns the operating-system path of the log folder of the device whose state is in dir, or "" when it has none.

### `TestReadOccurrencesBatches`

Batched reads return consecutive occurrences in order, within one segment.

### `TestReadOccurrencesStaysInOneSegment`

A batch never crosses a segment boundary.
