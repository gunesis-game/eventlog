# Code notes: `internal/drivebackend`

These notes hold what the code's comments would otherwise say. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md#drive-backend-d-085); where the two differ, architecture.md wins and this file is corrected.

## backend.go

### `Options`

`Owner` is the log owner's Google account, from the settings file; `Account` is the account this device signed in with; `CacheFile` is a file in the device state directory where the eventlog folder's ID is cached, or empty for no cache. Account comparisons ignore case.

### `Backend`

Backend is the file-system boundary's backend for the `eventlog` folder on Google Drive (D-085). Its root is that folder; the device state directory, with the ownership lock, stays on the local OS backend, which `storage.OpenFolders` takes separately. Operations are serialized by one mutex, as in the OS backend.

- `ids` maps storage paths to Drive file IDs, filled as paths are resolved. Storage never reuses a file name in normal operation (segment IDs only grow), so an ID stays valid for its path for the life of the process. An ID whose file was trashed by another device still reads, which is what lets reads in progress finish (D-067).
- `folders` records which resolved paths are folders.
- `content` holds the current bytes of files this backend wrote, keyed by file ID. Each file has one writer, so these bytes are authoritative: appends extend them and re-upload the whole file, and reads of them need no call. Files written by other devices are never held here.

### `Open`

Open finds the eventlog folder (see `findRoot`), and on a device signed in as the owner accepts every pending ownership offer in the folder (D-069).

### `mapError`

mapError turns Drive's errors into the boundary's: 404 is `fs.ErrNotExist`; 403 other than a rate limit is `fs.ErrPermission`, which is how a Viewer's writes, an Editor's trash of a handed-over file, and an unshared folder reach storage.

### `quote`

quote writes a value as a quoted Drive query string, escaping backslashes and quotes.

### `oldest`

oldest picks the winner among files with one name: the earliest creation time, then the smaller file ID (D-077).

### `(*Backend).childLocked`

childLocked looks up the untrashed child of a folder by name, the oldest if there are several.

### `(*Backend).createLocked`

createLocked creates a file with its content in one upload, then looks the name up again. When the lookup sees only the newly created file or no file, it waits 100 ms and performs exactly one additional lookup to allow a concurrent create to become visible. If another file wins by creation time and ID (D-077), this one trashes its own file, adopts the winner's ID, and reports `fs.ErrExist`, so the caller reads the winner instead. This reconciliation is bounded to one additional Drive list call per create. A device not signed in as the owner then offers the new file to the owner (D-069).

### `(*Backend).MakeDirectory`

MakeDirectory creates each missing folder of the path. A lost race for a folder name is settled the same way as for files, except that the winner is adopted without an error, since creating a folder is idempotent.

### `(*Backend).CreateExclusive`

CreateExclusive reports `fs.ErrExist` when the name already exists, or when another device's create of the same name wins.

### `(*Backend).Read`

Read serves files this backend wrote from memory and downloads others: the requested range only, or the whole file when the length is open (-1). A range that does not come back whole is an error, as on the OS backend.

### `(*Backend).Append`

Append re-uploads the whole file with the bytes added, which is why Drive segments are kept small (1 MiB). The upload is durable when it returns.

### `(*Backend).Truncate`

Truncate re-uploads the file cut to size, or extended with zero bytes, as the OS backend's truncate does.

### `(*Backend).Sync`

Sync only checks that the file exists: every upload is already durable.

### `(*Backend).Replace`

Replace uploads new content to the existing file, a single atomic revision, so readers see the old or the new content. A missing file is created; if another device's create of the same name wins, Replace reports `fs.ErrExist` rather than overwrite the winner, and storage reads the winner's content (`ensureIdentity` in [storage.md](storage.md#layoutgo)).

### `(*Backend).Rename`

Rename over an existing target uploads the source's content as the target's new content, then trashes the source, so readers of the target never find it missing (D-085). Without a target it renames the source, moving it when the folder changes.

### `(*Backend).Remove`

Remove moves the file to the Drive trash (D-067).

### `(*Backend).List`

List returns one entry per name, the oldest file's, in creation order.

### `ErrNoLocks`

The eventlog folder takes no ownership locks: the one-process lock lives in the device state directory on the local backend.

## rootfolder.go

### `ErrNotShared`

ErrNotShared reports that the signed-in account cannot see the owner's eventlog folder, or that it does not exist yet and only the owner's devices may create it (WS-04).

### `findRoot`

findRoot returns the ID of the eventlog folder: a folder tagged `appProperties` `eventlog=root`, owned by the configured owner, untrashed, the oldest if there are several (D-065). A cached ID is checked with one `get`; when it no longer qualifies, or there is no cache, the folder is searched for. When none exists, the owner's device creates it and searches again, so two owner devices creating it at once settle on the oldest; any other account gets `ErrNotShared`. The found ID is cached for the next start.

### `isRoot`

isRoot checks every property of the eventlog folder, so a folder with the tag but another owner, which anyone could create in their own Drive, is never taken for it.

## ownership.go

### `offerOwnership`

offerOwnership offers a new file to the owner: asking to share the file with the owner returns the owner's permission inherited from the folder, and setting `pendingOwner` on it is the offer (D-069). The research behind this is in [drive-access-model.md](../research/drive-access-model.md).

### `acceptPendingOffers`

acceptPendingOffers walks the eventlog folder and, for every file or folder the owner does not own, accepts the owner's pending offer if there is one. It runs at the start of the owner's devices; accepting when a change event names a new file comes with the board writer.

## fixture_test.go

The fixture starts the emulator with a clock that moves one millisecond per reading, so files created back to back get distinct creation times and the oldest-wins rule is deterministic. It signs the owner, an editor, a viewer, and a stranger in to Drive, opens backends for them, and serves a backend through the real file-system server and client.

## backend_test.go

### `TestRootFolderFoundByTagAndOwner`

Before the owner creates the folder, other accounts get `ErrNotShared`. A tagged folder in another account's Drive is ignored, and a later duplicate created by the owner loses to the oldest. After sharing, the editor finds the owner's folder; with a cache file, its next start makes one `get` and no search. An unshared account still gets `ErrNotShared`.

### `TestFileContractOnDrive`

Every operation of the boundary's file contract through the file-system server on Drive: folders made idempotently, exclusive create, appends returning the new size, whole and ranged reads by the writing device and by another device, reads past the end refused, truncate, sync, replace keeping the same file, rename to a new name, rename over an existing target (an earlier reader of the target then reads the new content), list with folders, remove, and missing files reported as `fs.ErrNotExist`; locks are refused.

### `TestDuplicateNamesOldestWins`

With two files of one name, reads see the oldest, the listing shows the name once, and an exclusive create of it reports `fs.ErrExist`.

### `TestCreateReconciliationBounded`

A single file creation makes exactly three Drive list calls: the initial existence check, immediate post-create reconciliation, and one bounded recheck. The created content is readable and only one live file remains.

### `TestRacingCreatesKeepOneFile`

The owner's and the editor's backends replace a new name at the same moment, with call latency so both see it missing: each either wins or gets `fs.ErrExist`, both then read the same content, which a winner wrote, and exactly one untrashed file has the name.

### `TestOwnershipHandover`

Folders and files an editor creates are owned by the editor and carry an ownership offer to the owner; after an owner's device starts they are owned by the owner, and the editor can still append but no longer remove them.

### `TestRemoveMovesToTrashAndReadsFinish`

A removed file is in the trash; another device that had started reading it finishes its read; a device starting afterwards finds it missing.

### `TestViewerIsRefusedWrites`

A Viewer reads, and every write (folder, create, append, replace, remove) is `fs.ErrPermission`.

## storage_test.go

These tests run the real store, `storage.OpenFolders`, with its device state on a local OS backend and its log on Drive.

### `TestEventLogOnDrive`

The owner's and the editor's devices start together, with call latency so their creates of `log.json` race, and share one log identity. Each reads the other's log after a refresh. The owner's device, with tiny segments, compacts: replaced segments go to the trash, the editor keeps its earlier view until it refreshes and then reads the whole history. After a restart from the same device state the owner's device is the same device, holds its whole history, and keeps writing where the editor sees it.

### `TestViewerDeviceOnDrive`

A Viewer's device opens as storage that refuses writes, reads the writer's log, and creates no device folder.

## backend_bench_test.go

### `BenchmarkDriveAppend`

B-WS02: one 128-byte append to a segment on Drive through the file-system server, checking each returned size and the segment's final content, and reporting Google calls and bytes per append. Each append re-uploads the whole segment, so bytes per append grow with the segment.

### `BenchmarkDriveCreateExclusive`

B-WS03: creates a uniquely named empty file exclusively in Drive through the file-system boundary, checks the final listing count, and reports Google calls, list calls, and transferred bytes per create. The bounded reconciliation adds at most one Drive list call per create.
