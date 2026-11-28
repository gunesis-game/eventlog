# Code notes: `filesystem`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## backend.go

### Package `filesystem`

Package filesystem is eventlog's file-system boundary. internal/storage calls the HTTP Client; the Client talks to a localhost Server; the Server enforces the file contract and delegates to a Backend.

### `ErrLocked`

ErrLocked reports that an ownership lock is already held.

### `ErrChangeEventsUnavailable`

ErrChangeEventsUnavailable reports that the backend cannot provide live file-change notifications. File operations remain available.

### `ChangeEvent`

ChangeEvent identifies a file whose contents may have advanced.

### `ChangeEventSource`

ChangeEventSource is an optional Backend capability. The returned channel closes when the stream ends; callers may reconnect and catch up from storage.

### `Entry`

Entry is one item of a folder listing.

### `Backend`

Backend performs file operations on one storage root. Paths are clean, slash-separated, and relative to the root. A missing file is reported with fs.ErrNotExist, an existing one on exclusive create with fs.ErrExist, and an operation the storage does not permit with fs.ErrPermission.

Each operation must meet the contract the Server promises clients: CreateExclusive, Replace, and Rename are atomic and durable on success; Append is ordered and returns the new size; Sync makes earlier appends durable; Read returns exactly the requested range.

### `unencryptedHTTP2`

unencryptedHTTP2 selects HTTP/2 over cleartext TCP with prior knowledge and nothing else: no HTTP/1.1 and no deprecated Upgrade: h2c handshake.

## changeeventbackend.go

### `changeEventBackend`

changeEventBackend is a Backend with a separate source of change events.

### `WithChangeEvents`

WithChangeEvents returns backend with source as its change-event capability, so the Server streams source's events on /events (D-063). The Drive backend composes its file operations with the change board this way.

### `(*changeEventBackend).ChangeEvents`

ChangeEvents opens a stream from the change-event source.

## changeeventstream_test.go

### `streamServer`

streamServer starts an HTTP/2 server standing in for the file-system Server on /events, answering with status and body, and returns a client of it. The client's own parsing is what these tests verify.

### `TestChangeEventStreamParsesEvents`

The client returns each change event in order, ignores comments and events of other kinds, joins multi-line data, and reports the end of the stream as io.EOF.

### `TestChangeEventStreamRejectsInvalidEvents`

A change event with an invalid path, a negative size, or data that does not decode is an error, not an event.

### `TestChangeEventStreamStatuses`

A server answering 501 or 503 reports ErrChangeEventsUnavailable with its message; any other failure is an error that is not.

### `TestChangeEventsOnServer`

The OS backend has no change events, so its server reports ErrChangeEventsUnavailable; a request with the wrong token is refused.

## client.go

### `Client`

Client performs file operations on a Server's storage root. Its errors match the Backend contract: fs.ErrNotExist, fs.ErrExist, fs.ErrPermission, and ErrLocked.

### In `Client`

prefix is the folder every path is relative to; empty for the root.

### `NewClient`

NewClient returns a client for the server at base, presenting token.

### In `NewClient`

Every request is a stream on one long-lived HTTP/2 connection, so concurrent store goroutines never open or close connections (D-055).

### `(*Client).Sub`

Sub returns a client for the folder dir, relative to c's folder, sharing c's connection. Paths given to it, including lock names, are relative to dir.

### `(*Client).do`

do sends one request and returns the response body of a 2xx reply.

### `(*Client).Read`

Read returns length bytes at offset, or the rest of the file when length is negative.

### `ChangeEventStream`

ChangeEventStream is a live stream of generic file-change hints.

### `(*Client).ChangeEvents`

ChangeEvents opens the backend's server-sent change-event stream. The initial events, if any, are supplied by the backend.

### `(*ChangeEventStream).Next`

Next returns the next change hint, or io.EOF when the stream ends.

### `(*ChangeEventStream).Close`

Close closes the change-event stream.

### `(*Client).Close`

Close releases idle connections, including those of clients sharing them through Sub.

## client_bench_test.go

### Before `benchmarkClient`

Smoke benchmarks for the file-system boundary (docs/project/benchmarks.md): every request goes through client, server, and OS backend. No numeric targets are approved (D-040).

### `BenchmarkReadRoundTrip`

One ranged read of 200 bytes.

### `BenchmarkSmallAppend`

Small (128-byte) append operations to one file.

## contract_test.go

### `openClient`

openClient starts a server over an OS backend in a temporary directory.

### `TestCreateAppendReadTruncateSync`

Files are created exclusively, appended, read in ranges, truncated, and synced through client, server, and OS backend.

### `TestReplaceRenameRemoveList`

Files are replaced and renamed atomically, removed, and listed; a missing file is fs.ErrNotExist.

### `TestOwnershipLock`

An ownership lock has one holder at a time; a held lock is refused until released.

### `TestServerRejectsBadRequests`

The server refuses invalid paths, ranges, and operations, and requests without the token.

### `TestParseRange`

Byte ranges parse only in the form the client sends.

### `TestReopenAndMissingFolder`

Data survives a new server over the same directory, and creating a file in a missing folder fails rather than succeeding silently.

### `TestSingleHTTP2Connection`

The server speaks only HTTP/2 with prior knowledge, and the client carries every concurrent request on one connection.

### `TestSubClient`

A Sub client works inside its folder: paths and lock names are relative to it, and paths cannot leave it.

## lock_unix.go

### `acquireLock`

acquireLock takes an exclusive, non-blocking advisory lock that the operating system releases when the owning process exits.

## lock_windows.go

### `acquireLock`

acquireLock opens the lock file with no sharing, so any other open of it fails until the owning handle closes, which the operating system does when the owning process exits.

## osbackend.go

### `OSBackend`

OSBackend stores files in a directory of the local operating system. It keeps one open handle per file and closes it before the file is renamed or removed, which Windows requires. Operations are serialized.

### In `OSBackend`

readOnly marks handles opened only for reading, because the operating system refused write access.

### `NewOSBackend`

NewOSBackend returns a backend rooted at directory, creating it if absent.

### `(*OSBackend).readHandle`

readHandle returns an open handle for reading an existing file, opening it on first use: for writing too when the operating system permits, otherwise for reading only.

### `(*OSBackend).writeHandle`

writeHandle returns an open handle for writing an existing file, reopening a read-only handle; a refusal is the operating system's fs.ErrPermission. It deliberately avoids O_APPEND: Windows disallows truncating such handles.

### `(*OSBackend).Replace`

Replace writes a synced temporary sibling and renames it over p.

### `(*OSBackend).Lock`

Lock takes the operating-system ownership lock for name, which the operating system releases when the process exits.

### `(*OSBackend).Close`

Close releases every open handle and lock.

### `renameWithRetry`

renameWithRetry renames old to new. On Windows a rename over a file that another process (an indexer or virus scanner) briefly holds open fails with access denied, so it is retried for a short bounded time there.

### `syncDirectory`

syncDirectory makes directory entry changes durable where the platform supports syncing a directory handle. Windows does not, and NTFS metadata journaling covers renames, so it is a no-op there.

## path.go

### `cleanPath`

cleanPath validates a storage-relative, slash-separated path. The empty path is the storage root.

### `IsFilePath`

IsFilePath reports whether p names a file below the storage root: a valid storage path other than the root itself.

## permission_test.go

### `readOnlyBackend`

readOnlyBackend refuses every change with fs.ErrPermission.

### `TestPermissionErrorCrossesTheBoundary`

A backend's fs.ErrPermission reaches the client as fs.ErrPermission, and reads still work.

### `TestOSBackendReadOnlyFile`

A file the operating system will not let this process write is still read, and a write to it is refused with fs.ErrPermission.

## server.go

### `Server`

Server exposes a Backend over HTTP on 127.0.0.1, at a random port, to clients presenting its random bearer token. It speaks only HTTP/2 over cleartext TCP with prior knowledge (RFC 9113 section 3.3), so one connection carries every concurrent request (D-055).

### `Serve`

Serve starts a server for backend. Close stops it and closes the backend.

### `(*Server).URL`

URL returns the server's base URL.

### `(*Server).Token`

Token returns the bearer token clients must present.

### `(*Server).Close`

Close stops serving and closes the backend.

### `writeError`

writeError maps backend errors to the contract's status codes.

### `parseRange`

parseRange parses "bytes=a-b" (inclusive) into an offset and length; an absent header means the whole file (length -1).
