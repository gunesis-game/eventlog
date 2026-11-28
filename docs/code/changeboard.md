# Code notes: `changeboard`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## source.go

### Package `changeboard`

Package changeboard reads the change board of D-063: the "latest position per device" records the Google Drive backend keeps in Firebase Realtime Database at /eventlog/{logID}/devices/{uid}/{deviceID} = {"path", "size"}. It turns the board's server-sent event stream into the generic file-change events of the file-system boundary. It is a provider package: only the web backend behind the file-system boundary uses it.

### `Source`

Source streams one log's change board as file-change events. It implements filesystem.ChangeEventSource.

### `New`

New returns a Source for the board of logID in database. idToken returns a current Firebase ID token for each new stream; a stream ends when its token expires, and the caller reconnects.

### `(*Source).ChangeEvents`

ChangeEvents opens a stream of the board. Its first events are the board's current entries, a catch-up on connect, followed by each entry written while the stream is open. The channel closes when the stream ends: the context is done, the connection drops, the ID token expires, or the rules stop allowing the read. A database that refuses the stream, because it is switched off, over its plan's limits, or not shared with this account, is reported as filesystem.ErrChangeEventsUnavailable.

### `forward`

forward sends the change events of each board event until the stream ends.

### `changes`

changes returns the board entries a put or patch wrote, in path order. Board depth is uid, then device; an entry is written whole, so writes below an entry name no entry and yield nothing.

### `entries`

entries returns the valid entries in data, the value at the given depth below the board. Deleted entries (null) and malformed ones are skipped: the board holds hints only, and storage stays authoritative.

## source_bench_test.go

### `BenchmarkBoardChangeEvent`

One board entry written by the owner reaches another device's file-system client as a change event, through the emulated database, the change board Source, the file-system server, and the client. Checks each event and fails rather than hangs. Reports the Google calls and bytes per operation (docs/project/benchmarks.md); no numeric targets are approved (D-040).

## source_test.go

### `clock`

clock is a controlled clock for the emulator, so tests can expire tokens.

### `fixture`

fixture is an emulator with the owner and a viewer signed in, the viewer a member of the log, and the database client both use.

### `signIn`

signIn signs an account in to Google and exchanges its ID token for a Firebase session, all through the emulator.

### `(*fixture).source`

source returns a change board Source reading as session.

### `serve`

serve starts a file-system server whose backend takes its change events from source, and returns a client of it.

### `(*fixture).write`

write puts the owner's board entry for device.

### `expect`

expect reads the stream's next event and checks it.

### `TestBoardStreamsCatchUpThenChanges`

The stream starts with the board's current entries, then carries each entry written while it is open, whether put whole or patched in under a device's parent; deleted and malformed entries yield no event.

### `TestBoardRefusedIsUnavailable`

A database that refuses the stream, because it is switched off or the account is not a member, is reported to the file-system client as ErrChangeEventsUnavailable; a failed sign-in is reported as an error.

### `TestBoardStreamEnds`

The stream ends, and the client sees its end, when the ID token expires, when the database drops the connection, and when the rules stop allowing the read.

### `TestBoardStreamStopsOnCancel`

Cancelling the source's context closes its channel and the database stream.
