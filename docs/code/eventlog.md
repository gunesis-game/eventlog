# Code notes: the root package `eventlog`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## benchmark_test.go

### Before `benchmarkWait`

Representative smoke benchmarks for the approved catalogue in docs/project/benchmarks.md. Each checks the correctness of its workload; they are not the full workload/profile protocol and carry no numeric targets (D-040).

### `benchmarkWait`

benchmarkWait bounds every wait, so a lost notification or commit fails the benchmark instead of hanging it.

### `openBenchmarkRuntime`

openBenchmarkRuntime opens a runtime on a fresh directory and closes it (test-only) when the benchmark ends.

### `receiveAmount`

receiveAmount waits for the next notification and checks it carries amount.

### `writeBenchmarkHistory`

writeBenchmarkHistory commits size occurrences of one Order, with amounts 0 to size-1, directly to a store in dir.

### `BenchmarkReplayDelivery`

Initial replay of a committed history of 1,000 occurrences through one Channel Reader, in order.

### `BenchmarkAppendEvent`

Append individual Events through transactions on one Channel. Each operation sends 64 changes, one per transaction, and waits until all are committed; consecutive sends may share a group commit.

### In `BenchmarkAppendEvent`

Each transaction changes the amount, so each commits one occurrence.

### `waitStoreCommitted`

waitStoreCommitted waits until the store has committed want occurrences of the Channel, waking on each commit.

### `BenchmarkNotificationDelivery`

Successful live notification delivery, from sending a change until its notification is received.

### `BenchmarkConcurrentPrepare`

Eight concurrent PrepareLog calls on one shared runtime, each for its own Order on the same Channel. The first round creates the live instances; later rounds reuse them.

### `prepareBenchmarkCaller`

prepareBenchmarkCaller prepares caller i's Order and records the result.

## channel.go

### `Channel`

Channel is implemented by consumer-defined Channel pointer types. The factory passed to PrepareLog receives the notification and error channels eventlog sends on; the Channel stores them and returns them from Notifications and Errors. Errors must be received: a rejected transaction pauses the Channel until its error is received.

Events delivered on Notifications, and the Events in a ChannelError, are isolated snapshots. Their Transaction channel is nil; change the live Event returned by PrepareLog instead.

## channelerror.go

### `ErrorKind`

ErrorKind classifies a ChannelError.

### `TransactionRefused`

TransactionRefused means the transaction function returned an error.

### `TransactionPanicked`

TransactionPanicked means the transaction function panicked.

### `InvalidState`

InvalidState means the transaction left a changed identity, an invalid field value, or a Channel change without an Event change.

### `CommitFailed`

CommitFailed means saving the batch failed; every transaction in it was rolled back.

### `ReaderFailed`

ReaderFailed means committed history could not be read or decoded. The Channel's streams close after this error.

### `DeliveryFailed`

DeliveryFailed means notification delivery retries were exhausted. The Channel's streams close after this error.

### `WriteNotPermitted`

WriteNotPermitted means the transaction changed an Event while the storage does not permit this device to write, so it was rolled back. Transactions that change nothing still run; replay and notifications continue.

### `ConcurrentChange`

ConcurrentChange means two devices changed the same Event, each without knowing of the other's change. Events holds both occurrences, the one that holds the Event's current state first; every device settles on the same one. It is informational: nothing is rejected or paused.

### `HistoryMissing`

HistoryMissing means part of another device's log is missing, such as a file removed from shared storage, and this Channel may depend on it. Cause names the device and where its missing history starts. Occurrences that depend on it are held, never skipped, and delivery resumes in order if the history returns; everything else keeps flowing.

### `ErrorKind.rejectsQueued`

rejectsQueued reports whether the kind rejects a transaction, which also rejects every transaction sent before the error is received.

### `ChannelError`

ChannelError is delivered on a Channel's Errors stream. For a rejected transaction, its changes were rolled back and every transaction sent before the error was received is rejected too.

### In `ChannelError`

Cause is the transaction function's error, the panic value, the field problem, or the I/O error.

Events holds isolated copies of the attempted values of each Event the failed transaction changed, of every Event in the batch for CommitFailed, or of the two concurrent occurrences for ConcurrentChange.

### `(*ChannelError).Unwrap`

Unwrap returns Cause.

### `describeEvent`

describeEvent names an Event by its type and logical identity.

## channelruntime.go

### `liveEvent`

liveEvent is one adopted live Event of a Channel, keyed by logical identity.

### In `liveEvent`

committed is this device's count of the Channel's occurrences at the last occurrence of this Event the transaction processor committed; only the processor uses it.

### `channelRuntime`

channelRuntime is the single runtime of one logical Channel: its adopted live pointer and live Events, its notification and error streams, its shared transaction channel, and its one unified Reader progression.

### In `channelRuntime`

current is, per logical Event, the delivered occurrence holding its converged current state, and currentChannel the one whose Channel fields are the Channel's: of every occurrence delivered, the one with the greatest clock reading. The Reader sets them; the transaction processor applies the stale ones to the live instances (D-075).

converged is signalled after the current state changes.

streamMu guards closing the streams against in-flight error sends.

### `(*channelRuntime).adoptEvent`

adoptEvent returns the live Event for a logical identity, adopting the candidate when the identity is new; a candidate whose Event has a current state takes it in place of its constructor values (D-075).

### `(*channelRuntime).currentOf`

currentOf returns the occurrence holding an Event's current state, or nil.

### `(*channelRuntime).converge`

converge records a delivered occurrence: when current, it holds its Event's current state, and when its clock reading is the greatest yet delivered its Channel fields are the Channel's. It then signals the transaction processor.

### `(*channelRuntime).liveEvents`

liveEvents returns the adopted live Events in adoption order.

### `(*channelRuntime).deliverError`

deliverError blocks until the consumer receives err. It returns false without delivering when the streams are closed or the runtime has stopped.

### `(*channelRuntime).terminate`

terminate ends this Channel's Reader after a fatal error: it delivers the error, then closes the error and notification streams. Persistence and other Channels continue.

## config.go

### `ErrConfigAlreadySet`

ErrConfigAlreadySet is returned by Config after configuration has already succeeded.

### `ErrConfigNotInitialized`

ErrConfigNotInitialized is returned by PrepareLog before Config succeeds.

### `Option`

Option is one configuration setting passed to Config.

### `Storage`

Storage selects where the log is stored. Local is implemented; Web records the approved provider-neutral web-storage settings, but its runtime backend is not yet initialized.

### `Local`

Local stores the log in a directory on this device. A relative Directory is resolved against the working directory and lexically cleaned when Config runs. Config does not create the directory; PrepareLog does.

### `WithStorage`

WithStorage sets the required storage.

### `Config`

Config sets the process-wide eventlog configuration exactly once. It validates every option before publishing; a failed Config may be retried.

## web.go

### `Web`

Web selects web storage with a JSON settings file and a per-device state directory. Both paths are resolved against the working directory and lexically cleaned during Config. The settings file is reserved for the web backend; Config does not read it or create either path. Until web runtime initialization is implemented, PrepareLog fails explicitly rather than opening the device state directory as local storage.

### `(*Web).resolve`

resolve validates and normalizes the settings-file and device-state paths, returning the device-state directory for the configuration's storage location.

### `(*Web).settingsFilePath`

settingsFilePath returns the normalized settings-file path.

### `resolveWebPath`

resolveWebPath rejects empty and NUL-containing paths, resolves relative paths against the working directory, and cleans the result.

## web_test.go

### `TestWebStorageDescriptor`

Web configuration accepts and normalizes both paths without creating them. Invalid and duplicate storage settings are rejected, and runtime initialization refuses Web rather than falling back to local storage.

## declaredschema.go

### `resolveSchema`

resolveSchema resolves an Event or Channel instance's Fields declaration.

## declaredschema_test.go

### `TestResolveSchemaReadsFieldsDeclaration`

A declared Fields() resolves the type's field names; a panicking or missing Fields() is rejected.

## doc.go

### Package `eventlog`

Package eventlog provides a process-scoped, disk-backed append-only event log.

The public API and persistence behavior are defined by the project requirements and architecture specifications.

## event.go

### `Event`

Event is implemented by consumer-defined Event pointer types. Fields declares the direct fields eventlog persists, including exactly one IdentityOf field. Transaction returns the channel the Event's factory received: send a function on it to change the Event, and optionally its Channel, atomically. Concrete Event values arrive on a Channel's Notifications stream through this common interface.

## example_test.go

### `InvoiceIssued`

InvoiceIssued is a consumer-defined Event.

### `Ledger`

Ledger is a consumer-defined Channel.

### `Example`

A consumer compiles against only the approved public API. The example is compiled but not run, because Config is one-time per process.

## fields.go

### `Fields`

Fields is the set of direct struct fields an Event or Channel exposes for persistence. Build it from FieldOf, FieldOfNullable, and exactly one IdentityOf.

### `Field`

Field is an opaque selection of one direct struct field. Create it with FieldOf, FieldOfNullable, or IdentityOf.

### `primitive`

primitive lists the supported persisted field value types, including named types over them. uintptr and complex values are intentionally excluded.

### `FieldOf`

FieldOf selects a non-nullable primitive field, for example FieldOf(func(o *Order) *int64 { return &o.Amount }).

### `FieldOfNullable`

FieldOfNullable selects a nullable primitive field (a pointer field), for example FieldOfNullable(func(o *Order) **string { return &o.Note }).

### `IdentityOf`

IdentityOf selects the UUID identity field, whose type must have underlying type [16]byte, for example IdentityOf(func(o *Order) *OrderID { return &o.ID }).

## logruntime.go

### `errRuntimeStopped`

errRuntimeStopped is returned internally when a test closes a runtime. The production runtime is process-lifetime scoped and never stops.

### `runtimePolicy`

runtimePolicy holds internal buffer, batch, and retry parameters. They are implementation/test policy, not public configuration.

### In `runtimePolicy`

deliveryFault is a test-only fault-injection hook; nil in production.

### `logRuntime`

logRuntime is the process-scoped owner of storage, decoder registrations, Channel runtimes, their Readers, and their transaction processors. It is not tied to any PrepareLog caller's Context.

### `occurrenceStore`

occurrenceStore is the authoritative append log the runtime persists to, and the logs of every device it reads from; *storage.Store implements it.

### In `occurrenceStore`

Device is this device's identity; Devices are the other devices whose logs are read.

Changed is closed on the next commit and the next refresh of other devices' logs.

Delivered records that another device's occurrence count of a Channel was delivered, with its clock reading.

Committed is how many occurrences of a Channel this device has committed.

WriteRefusal returns the storage's permission error while it refuses this device's writes, and nil while writes are permitted.

### `(*logRuntime).close`

close stops every worker and releases storage. It is test-only; eventlog exposes no shutdown and the production runtime lives until process exit.

### `sharedLogRuntime`

sharedLogRuntime returns the process runtime, starting initialization at most once at a time. Concurrent callers share the same attempt and each honors only its own Context; a failed attempt may be retried later. Web storage is refused until its backend is wired in, so its device state directory can never be mistaken for a local log.

## multidevice_test.go

### `sharedStorage`

sharedStorage serves one directory holding the device state folders of several test devices and one shared log folder, as Web storage will, through the real file-system server and client.

### `(*sharedStorage).restart`

restart serves the directory afresh, so the previous server releases its open files, which Windows needs before they are moved.

### `(*sharedStorage).device`

device opens the runtime of a device with its own state folder, named name, on the shared log.

### `(*sharedStorage).logDir`

logDir returns the operating-system path of a device's log folder.

### `refresh`

refresh reads what other devices have appended, as a file-change event will once storage sends them.

### `(*sharedStorage).lastVector`

lastVector returns the version vector of the last Event record in a device's log.

### `TestOtherDevicesOccurrencesAreDelivered`

Another device's occurrences are delivered after a refresh, and an occurrence written after delivering them counts them in its version vector, so it is not a conflict on the device that wrote them.

### `TestConcurrentChangesConverge`

Changes of one Event made on two devices, each without knowing of the other, are reported as ConcurrentChange on both; every device, a new one and a restarted one included, settles on the same current state and replays the occurrences in the same order.

### `TestDependentsWaitForMissingHistory`

When another device's history is missing, the occurrences that depend on it are held, never skipped, HistoryMissing is reported once, unrelated occurrences keep flowing, and delivery resumes in order when the history returns.

### `readLive`

readLive reads a live Event's amount and its Channel's region inside a transaction, the race-free way to read live fields.

### `TestLiveInstancesTakeOtherDevicesChanges`

Another device's commit sets the live Event and Channel to the converged state, and local transactions interleaved with remote ones start from it.

### `TestOwnDeliveriesKeepLaterLocalChanges`

A device's own delivered occurrences never take its live Event back to an older state while later local transactions are being committed. The Reader is slowed so it lags behind the transaction processor.

### `TestLiveInstancesTakePersistedStateAfterRestart`

After a restart, live instances hold the persisted current state instead of their constructor values, whether prepared before or after replay reaches them.

### `TestConcurrentChangesConvergeLiveInstances`

After concurrent changes, both devices' live Events hold the same current state.

### `TestConvergedStateNeverWritesIdentity`

Applying the converged state never writes an identity field, even from a snapshot holding a different identity, and writes only the other fields whose values differ. A nullable field holds a pointer, so rewriting it with an equal value would replace the pointer; it must stay the same one.

### `TestConvergedStateNeverRacesWithIdentityReads`

Reading identity fields outside a transaction while other devices' changes are applied to the live Event and Channel never races with a write; the race detector, which CI runs on Linux, reports any write.

## permission_test.go

### `refusingStore`

refusingStore stands in for storage that refuses this device's writes: from the start when refusal is set, and from the first append once refuseAppends is set, as *storage.Store reports them.

### `TestStorageRefusingWritesRefusesChanges`

On storage that refuses this device's writes, a transaction that changes an Event is rolled back and refused with WriteNotPermitted, together with everything queued behind it; a transaction that changes nothing still runs, so live fields can be read safely; replay continues.

### `TestWriteRefusedWhileRunningSwitchesToWriteNotPermitted`

A commit refused while running is CommitFailed and rolled back; later changes are refused with WriteNotPermitted.

## preparelog.go

### `PrepareLog`

PrepareLog returns the live Event and Channel for the logical identities that newEvent and newChannel construct. Both type arguments must be pointer-to-struct types. Both factories are constructors only: they receive the channels eventlog uses, must set the identity field, and their result is discarded when that logical Event or Channel is already live.

newEvent receives the Channel's shared transaction channel, which the Event returns from Transaction. Each function sent on it is applied atomically, in send order with every other transaction of the Channel, and each changed Event becomes a committed occurrence delivered in order on the Channel's notification stream. Repeated preparation of the same logical identities returns the same live pointers.

### `resolveChannel`

resolveChannel constructs a Channel candidate and returns the runtime for its logical identity, adopting the candidate and starting its Reader and transaction processor when the identity is new.

### `constructEvent`

constructEvent builds an Event candidate wired to the Channel's transaction channel and validates its schema, fields, and identity.

### `callFactory`

callFactory runs a consumer factory, rejecting a panic or a nil result.

## process_test.go

### `runHelper`

runHelper re-executes the test binary as a consumer process. Each child is a fresh process with its own one-time Config and process-lifetime runtime.

### `TestHelperProcess`

TestHelperProcess is the child-process body; it is a no-op in normal runs.

### `scenarioConfig`

scenarioConfig checks the one-time configuration contract (RT-02, RT-03, API-02) in a fresh process.

### `scenarioAppend`

scenarioAppend commits each amount as one occurrence. With a negative final argument it terminates abruptly right after the last commit, before any notification is consumed (RT-09, N-11, N-13).

### `scenarioReplay`

scenarioReplay reads expected history, then appends one live occurrence.

### `TestProcessConfigContract`

In a fresh process, Config accepts the first valid configuration and follows the once-per-process contract.

### `TestProcessTerminationAndRecovery`

Committed history survives process termination and is replayed before newer occurrences; an interrupted trailing transaction is discarded; repeated lifetimes stay consistent; and re-delivery after a restart demonstrates possible duplicates.

## publicapi_bench_test.go

### `publicAPI`

The public-API benchmark shares one Config and one process-lifetime runtime across every run in this process, because Config is one-time per process. Its storage directory is left in the system temporary directory: the runtime holds it until the process exits.

### `BenchmarkPublicAppendAndReceive`

Through the public API only, send a change to an Event and receive its notification.

## reader.go

### `channelReader`

channelReader is a Channel's one Reader progression: it reconstructs every committed occurrence of the Channel, from this device's log and every other device's, and delivers each on the Channel's notification stream in causal order (D-057, D-058).

### In `channelReader`

delivered is the Channel's delivered version vector: per device, how many of its occurrences of the Channel have been delivered.

pending holds, per device, occurrences read but not yet delivered, in that device's order, starting just after its delivered count.

missing is, per device, where the missing history already reported on this Channel starts (D-070).

channelFields and channelSnapshot are the last Channel fields decoded, which most consecutive occurrences share.

### `occurrence`

occurrence is one reconstructed committed occurrence with its causal metadata, and the Event's and the Channel's fields when it was written.

### `(*channelReader).run`

run is the Channel's one continuous Reader progression. It waits for every decoder its existing history needs, then repeatedly delivers the next ready occurrence, waiting for a commit or a refresh of other devices' logs when none is ready and rechecking after each wake.

### `(*channelReader).next`

next returns the ready occurrence to deliver next, or nil when none is ready. An occurrence is ready when every occurrence its version vector counts has been delivered; among ready ones the earliest clock reading goes first, with device identity breaking ties, so every device replays the same history in the same order.

### `(*channelReader).head`

head returns a device's next undelivered occurrence of the Channel, reading a batch when none is pending, or nil when there is none yet. Another device's log that cannot be read now has none yet; its missing history is reported by reportMissing.

### `(*channelReader).ready`

ready reports whether every occurrence o's version vector counts, other than o itself, has been delivered.

### `(*occurrence).before`

before reports whether o goes before p among ready occurrences, and which of two concurrent occurrences of one Event holds its current state: the earlier clock reading, then the lower device identity.

### `(*channelReader).deliverNext`

deliverNext advances the delivered vector past o, so transactions that follow its notification count it, updates the converged current state the live instances take, delivers o, and then reports a conflict when o is concurrent with its Event's current state.

### In `(*channelReader).deliverNext`

Of concurrent occurrences the greater clock reading holds the current state, so every device converges on the same one whatever the delivery order; an occurrence that knows of the current state replaces it.

### `descends`

descends reports whether vector v counts every occurrence u counts, so the occurrence of v was written knowing of the occurrence of u.

### `(*channelReader).reportMissing`

reportMissing reports, once per device and missing range, another device's missing history that this Channel may be affected by: the Channel has delivered occurrences of that device, or an occurrence waits on that device's occurrences past its readable history (D-070). It returns false when the runtime has stopped.

### `(*channelReader).affectedBy`

affectedBy reports whether the Channel has delivered occurrences of device or holds an occurrence waiting on more of them.

### `(*channelReader).awaitDecoder`

awaitDecoder waits indefinitely, without error, for a decoder to register.

### `(*channelReader).reconstruct`

reconstruct decodes a committed occurrence of device's log into a fresh concrete Event pointer, verifies its persisted identity, and keeps its causal metadata.

### In `(*channelReader).reconstruct`

The frame was schema-validated at recovery or before it was written; field values and identity are re-checked below during reconstruction.

### `(*channelReader).channelState`

channelState decodes the Channel fields an occurrence was written with.

### `decodeFields`

decodeFields decodes persisted record fields into a fresh instance of schema's type.

### `(*occurrence).supersededBy`

supersededBy reports whether o is one of this device's own occurrences older than committed, the count of the last occurrence this process committed, so the live instance already holds a later local change.

### `(*occurrence).copy`

copy returns an isolated copy of the occurrence's Event, apart from the one delivered as a notification.

### `(*channelReader).deliver`

deliver sends one occurrence, retrying the same occurrence with bounded backoff. Later occurrences cannot overtake it; exhaustion is fatal.

### `(*channelReader).sendNotification`

sendNotification blocks while the bounded notification buffer is full; that backpressure holds only this Reader, never persistence. A send on a stream the consumer closed is a delivery failure.

## runtime_test.go

### `TestTransactionsBecomeOrderedNotifications`

Each transaction that changes an Event becomes an ordered occurrence, delivered as a fresh isolated snapshot.

### `TestEveryTransactionIsAnOccurrence`

Every changing transaction is its own occurrence, so nothing between sends is lost (A-B-A stays three occurrences); a no-op persists nothing.

### `TestQueuedTransactionsAreGroupCommitted`

Queued transactions are group-committed in one persisted transaction.

### `TestBatchLimitSplitsCommits`

The batch limit bounds a group commit.

### In `TestBatchLimitSplitsCommits`

The gate and the first send form one batch, then two pairs.

### `TestFailureKeepsPrefixAndRejectsQueued`

The car scenario (D-051): when a transaction fails, the accepted prefix is kept, the failed one is rolled back, and everything queued behind it is rejected, so an impossible sequence is never recorded.

### `TestFailureOfFirstTransactionRejectsSequence`

A first failing transaction rejects the whole queued sequence.

### `TestInvalidTransactionsRollBack`

Panics and invalid state are rejected and rolled back.

### `TestFloatValidation`

A NaN field value is rejected as InvalidState and rolled back, and nothing is persisted.

### `TestRejectionPausesUntilReceived`

A rejection pauses the Channel until its error is received; anything sent before receipt is rejected, later sends proceed.

### `TestCommitFailureRollsBackBatch`

A failed commit rolls back every transaction in the batch.

### `TestChannelChangesTravelWithEvents`

A Channel change travels with the Event change it was made with, and a Channel record is written only when the Channel snapshot changed.

### In `TestChannelChangesTravelWithEvents`

(Channel, Event, Commit) + (Channel, Event, Commit) + (Event, Commit)

### `TestConcurrentTransactions`

Concurrent senders on many goroutines are serialized race-free.

### `TestPreparationReusesLiveInstances`

Preparation reuses live instances by logical identity; one Channel can hold many Events of one type.

### `TestSchemaConflict`

The same type with a different schema fails with ErrSchemaConflict.

### `TestPreparationRejectsInvalidArguments`

Invalid preparations fail before exposing values.

### `TestChannelsAreIndependent`

Channels are isolated; a slow one does not stall another or persistence.

### `TestBackpressureBoundsBufferWithoutStallingPersistence`

A consumer that never reads holds only a bounded buffer; persistence continues and the Reader resumes from its held position.

### `TestHeterogeneousEventsOnOneChannel`

Different concrete Event types share one Channel stream, in send order.

### `TestTransactionChangingSeveralEvents`

One transaction may change several Events; each becomes an occurrence.

### `TestReplayThenLiveAcrossRestart`

Restart replays committed history in order, then continues live on the same progression with no gaps.

### `TestReplayWaitsForRequiredDecoders`

Replay waits, without error, until every decoder the Channel's history needs is registered, then delivers in order.

### `TestDeliveryRetriesSameOccurrence`

A temporary failure retries the same occurrence and later occurrences cannot overtake it.

### `TestDeliveryRetryExhaustionTerminatesOnlyThatChannel`

Retry exhaustion terminates only that Channel's Reader with DeliveryFailed and closes its streams; persistence and other Channels continue, and history stays recoverable.

### In `TestDeliveryRetryExhaustionTerminatesOnlyThatChannel`

Anything queued behind the failure is rejected even though no one can receive the error; give the rejection time to finish before resending.

### `TestConsumerClosedStreamIsDeliveryFailure`

A consumer closing its own notification stream is a delivery failure.

### `TestUndecodableOccurrenceIsFatal`

A persisted record that does not match its registered type is never silently skipped.

### `TestCallerContextDoesNotOwnRuntime`

Cancelling a preparer's Context does not stop shared workers.

### `TestBurstOfCommitsDeliversEveryOccurrence`

Coalesced or missed wake-ups cannot lose commits because the Reader rechecks the committed log after each wake.

### `TestChannelErrorMessage`

ChannelError messages name the Channel, kind, Event, and cause.

### `failingStore`

failingStore makes appends fail on demand, to exercise commit failures.

### `TestRetrievalByIdentity`

Two Events of one type on one Channel, committed interleaved (2, then 3, then 2 again), are retrieved by identity after a restart: preparing each identity returns that Event with its own last committed state, whichever is prepared first, and the Channel replays every occurrence with its identity in commit order.

### `TestConcurrentConsumers`

Four consumers, each with its own Event and Channel, send and receive at the same time on separate goroutines; every consumer receives exactly its own occurrences, in order, and every occurrence is committed.

## publicapi_test.go

### `TestPublicAPIIsApproved`

The exported surface of the root package (constants, variables, function and method signatures, and type declarations with their exported fields, as `go/doc` filters them) is printed, sorted, and compared with `testdata/public-api.golden`, the approved surface ([API-13](../project/acceptance.md#layer-8--public-api-and-end-to-end-integration)). Any added, removed, or changed exported identifier fails the test. After a change is approved, `go test -run TestPublicAPIIsApproved -update-public-api .` rewrites the golden file, so the change shows in the commit's diff.

## testsupport_test.go

### Before `OrderID`

Consumer-style test types: named UUID identity types, primitives, named primitives, and nullable fields, mirroring how library consumers define them.

### `openTestRuntime`

openTestRuntime opens a runtime on dir and closes it (test-only) at cleanup.

### `gate`

gate blocks the Channel's transaction processor until released, so a test can queue transactions that are then applied together in one batch.

### `waitCommitted`

waitCommitted waits until the store holds n committed Event occurrences.

### `runtimeDirectories`

runtimeDirectories maps each test runtime to its storage directory, so tests can inspect the persisted records.

### `deviceLogDir`

deviceLogDir returns the log folder of the device whose state is in the storage directory dir, or "" before the device has an identity.

### `persistedRecords`

persistedRecords decodes every complete record in the device's segments, in segment order. A trailing line still being written is skipped.

### `lastChannelFields`

lastChannelFields returns the JSON fields of the last Channel record written for channelID.

### `read`

read runs fn inside a transaction, the race-free way to read live fields, and waits for it to finish.

### `waitPending`

waitPending waits until intake has moved n sends into the Channel's pending queue, so a released gate sees them all as one batch.

## transactionprocessor.go

### `transactionProcessor`

transactionProcessor applies one Channel's transactions in send order, rolls back rejected ones, and group-commits accepted ones. It is the only writer of the Channel's live instances while a transaction runs.

The consumer-facing transaction channel is unbuffered. An intake goroutine receives every send into the bounded pending queue, so a send completes only when intake has taken it. That makes "sent before the error was received" exact: while a failure awaits receipt, intake discards each send it takes.

### In `transactionProcessor`

committed is this device's count of the Channel's occurrences after the last batch this processor committed.

### `(*transactionProcessor).runIntake`

runIntake moves sends into the pending queue. On a failure it discards the queue and every further send until the consumer receives the error.

### `(*transactionProcessor).pauseUntilReceived`

pauseUntilReceived delivers failure, discarding every send taken before the consumer receives it. Once the streams are closed nothing can be received, so it returns at once.

### `liveState`

liveState is a captured snapshot of a Channel and a fixed list of its live Events, with their raw identity values.

### `transactionBatch`

transactionBatch collects accepted, uncommitted occurrences. original keeps each touched instance's state before the batch, for rollback on a failed commit.

### `(*transactionProcessor).run`

run applies batches of transactions and, between them, the converged current state, so every transaction starts from it.

### In `(*transactionProcessor).run`

A current state that changed before this transaction arrived is applied first.

### `(*transactionProcessor).applyConverged`

applyConverged sets the live instances whose current state changed to it, persisting nothing (D-059, D-075). A current state that is an older occurrence of this device than the last one committed for that instance is skipped: the live instance already holds the later local change, whose delivery will update the current state again.

### `restoreChanged`

restoreChanged writes the fields of snapshot that differ from instance's current values and leaves the rest untouched. It never writes the identity field: a converged state is always of the same Event or Channel, so its identity is never taken from a snapshot, whatever the snapshot holds.

### `(*transactionProcessor).processBatch`

processBatch applies transactions until the queue is empty or the batch limit is reached, then commits. On a rejection, the accepted prefix is committed and the failure is reported.

### `(*transactionProcessor).apply`

apply runs one transaction and validates the result. An accepted change adds one occurrence per changed Event; a rejected one is rolled back.

### In `(*transactionProcessor).apply`

Storage that refuses this device's writes still runs transactions, so live fields can be read safely; only a change is refused.

### `runTransaction`

runTransaction runs fn, converting a returned error or panic into a cause.

### `(*transactionProcessor).rollback`

rollback restores the state before a rejected transaction and returns its error, carrying copies of the attempted values of each Event it changed.

### `(*transactionProcessor).commit`

commit persists the batch atomically. On failure every transaction in the batch is rolled back.

### `(*transactionProcessor).reject`

reject hands a failure to intake and waits until the consumer has received it. Every transaction sent before then is rejected without being run.

## typeregistry.go

### `ErrSchemaConflict`

ErrSchemaConflict reports that a concrete Event type was prepared again with a different exposed field schema. The existing registration is unchanged.

### `typeRegistry`

typeRegistry holds Event decoder registrations for the runtime lifetime, keyed by concrete type. Readers waiting for a missing decoder wait on the changed channel, which is closed and replaced on every new registration.

### `(*typeRegistry).register`

register reuses an identical registration, rejects a conflicting schema for the same type, or adds a new registration.

### `(*typeRegistry).lookup`

lookup returns the registration for key, or nil plus a channel that is closed when any new registration occurs.
