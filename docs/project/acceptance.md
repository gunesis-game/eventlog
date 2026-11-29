# Acceptance test strategy

**Status:** Approved. Executable tests exist for the scenarios whose Tests column names them; their locations are mapped in [testing-strategy.md](testing-strategy.md#suite-locations), and observed results are recorded in [commands.md](commands.md). This document defines criteria, not evidence. Each table's Tests column lists the tests that name each scenario ([testing-strategy.md](testing-strategy.md#test-traceability)); a scenario showing `—` has no test yet, which is so only for unbuilt web-storage scenarios. Layers 1 to 9 are built; Layer 10 (web storage) is approved and partly built: WS-15 to WS-22 (the change board source, the service clients, the emulator, and the Drive backend) are covered, and WS-04 to WS-07, WS-12, and WS-14 partly.

This document defines the bottom-up acceptance-test layers and their observable pass conditions. Tests proceed from the lowest storage boundary upward. Each layer verifies its own contract without depending on higher-level components; higher layers build on the guarantees established below them. A small end-to-end suite verifies integration across layers but does not replace lower-layer tests.

The acceptance suite establishes correctness and recovery behavior. Performance is measured separately ([benchmarks.md](benchmarks.md)); numeric performance and memory targets are not acceptance criteria.

## Layer 1 — Disk and storage

Tests exercise filesystem interaction independently of Events, Channels, transactions, and the event-log runtime.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| D-01 | Create storage file | File is created at the expected location. | `TestCreateAppendReadTruncateSync` |
| D-02 | Write data | Written bytes can be read back unchanged. | `TestCreateAppendReadTruncateSync` |
| D-03 | Append data | New bytes are appended without changing existing bytes. | `TestCreateAppendReadTruncateSync` |
| D-04 | Read data | Reads return the correct bytes and handle EOF correctly. | `TestCreateAppendReadTruncateSync`, `TestParseRange` |
| D-05 | Truncate file | File length and remaining contents match the requested truncation. | `TestCreateAppendReadTruncateSync` |
| D-06 | Flush/sync | The storage layer reports sync failures rather than silently succeeding. | `TestCreateAppendReadTruncateSync` |
| D-07 | Close and reopen | Previously written data remains readable after reopening. | `TestReopenAndMissingFolder`, `TestReplaceRenameRemoveList` |
| D-08 | Missing storage directory | The storage layer handles the missing-directory condition according to its defined contract. | `TestOpenInitializesMissingStorage`, `TestReopenAndMissingFolder` |
| D-09 | Permission and I/O failures | Errors are surfaced without being mistaken for successful operations. | `TestCommitFailureRollsBackBatch`, `TestOSBackendReadOnlyFile`, `TestReadOnlyDirectory` |
| D-10 | Rename/replace | File replacement behaves correctly, including failure cases. | `TestReplaceRenameRemoveList` |
| D-11 | Platform parity | The same storage guarantees hold on Linux and Windows. | `TestCreateAppendReadTruncateSync`, `TestOwnershipLock`, `TestReplaceRenameRemoveList` |
| D-12 | Change-event stream | The file-system client receives, in order, each change hint the backend's change-event source produces, over the server's `/events` stream; comments and events of other kinds are ignored, and the end of the stream is reported. | `TestChangeEventStreamParsesEvents` |
| D-13 | Change events unavailable or invalid | A backend without change events, or whose source refuses, is reported as `ErrChangeEventsUnavailable`; any other failure, including a wrong token, is an error that is not; a hint with an invalid path, a negative size, or undecodable data is an error, not an event. | `TestChangeEventStreamRejectsInvalidEvents`, `TestChangeEventStreamStatuses`, `TestChangeEventsOnServer` |
| D-14 | Ownership lock | An ownership lock has one holder at a time: a held lock is refused until released, and the operating system releases it when the holding process exits. | `TestOwnershipLock`, `TestStorageLockIsExclusive` |
| D-15 | Boundary request validation | The file-system server refuses paths that leave the storage root, malformed ranges, and requests without the per-process token; a Sub client's paths and locks stay inside its folder. | `TestParseRange`, `TestServerRejectsBadRequests`, `TestSubClient` |
| D-16 | Single HTTP/2 connection | Client and server speak only HTTP/2 with prior knowledge, and every concurrent request of a client is a stream on one connection (D-055). | `TestSingleHTTP2Connection` |

Transaction recovery, incomplete-transaction truncation, and committed-record recovery belong to higher layers.

## Layer 2 — Persistence format and transaction

Tests verify on-disk representation and the boundary at which a group of records becomes a committed transaction. They do not require Events, Channels, or Readers.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| F-01 | Encode and decode a valid record | Decoding reproduces the original record without changing its meaning. | `TestEncodeDecodeRecord`, `TestRecordSchemaValidator` |
| F-02 | Persistence format version | Supported versions are identified and decoded correctly. | `TestEncodeDecodeRecord` |
| F-03 | Unsupported format version | Recovery reports an explicit error; it does not guess or silently reinterpret the data. | `TestDecodeRecordRejectsMalformedAndUnsupported` |
| F-04 | Record framing | Record boundaries are identified correctly, including consecutive records. | `TestRecordFramer`, `TestRecordFramerEmptyFrame` |
| F-05 | Incomplete record | An incomplete trailing record is distinguishable from a complete record. | `TestRecordFramerIncompleteTail`, `TestValidateRecordStreamIdentifiesIncompleteTransactionStart` |
| F-06 | Malformed record | A complete malformed record is rejected explicitly. | `TestDecodeRecordRejectsMalformedAndUnsupported`, `TestEncodeRecordRejectsSchemaInvalid`, `TestRecordFramerEmptyFrame`, `TestRecordSchemaValidator`, `TestRecordSchemaValidatorRejectsUnknownKind`, `TestRecoveryFailsClosedOnCorruption`, `TestValidateRecordStreamRejectsCommitWithoutRecords` |
| T-01 | Begin transaction | Transaction records are not visible as committed before the commit boundary. | `TestRecoveryTruncatesIncompleteTrailingTransaction`, `TestValidateRecordStreamRejectsCommitWithoutRecords` |
| T-02 | Successful commit | All records in a transaction become committed together. | `TestBatchLimitSplitsCommits`, `TestCommitFailureRollsBackBatch`, `TestFailureKeepsPrefixAndRejectsQueued`, `TestQueuedTransactionsAreGroupCommitted`, `TestSegmentStoreAppendAndRecover`, `TestTransactionChangingSeveralEvents`, `TestValidateRecordStreamCommittedTransactions` |
| T-03 | Interrupted transaction | Recovery discards the incomplete transaction from its beginning. | `TestRecoveryTruncatesIncompleteTrailingTransaction`, `TestValidateRecordStreamIdentifiesIncompleteTransactionStart` |
| T-04 | Complete transaction | Recovery preserves every record in a completed transaction. | `TestMultiOccurrenceTransactionRecovers`, `TestSegmentStoreAppendAndRecover`, `TestValidateRecordStreamCommittedTransactions` |
| T-05 | Transaction ordering | Committed transactions retain their original order. | `TestSegmentStoreAppendAndRecover`, `TestValidateRecordStreamCommittedTransactions` |
| T-06 | Repeated recovery | Recovering the same storage state repeatedly produces the same result. | `TestRecoveryTruncatesIncompleteTrailingTransaction` |

An incomplete trailing transaction is recoverable. A complete but malformed record is corruption and must fail closed. Checksums, exact framing sizes, and binary layout are determined by the persistence design, not assumed by these acceptance cases.

## Layer 3 — Metadata and recovery

Tests verify reconstruction of operational state from the authoritative committed append log. Derived metadata must never become a competing source of truth.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| M-01 | Initial metadata creation | Metadata is correctly derived from committed records. | `TestSegmentStoreAppendAndRecover` |
| M-02 | Missing metadata | Missing metadata is rebuilt from the authoritative append log. | `TestMissingManifestRecovery`, `TestRecoveryRebuildsDerivedIndex` |
| M-03 | Inconsistent metadata | Incorrect metadata is detected and rebuilt, or recovery fails explicitly if safe reconstruction is impossible. | `TestMissingManifestRecovery`, `TestRecoveryRebuildsDerivedIndex` |
| M-04 | Stale metadata | Metadata left behind by an interrupted operation does not hide or invent committed history. | `TestRecoveryCleansOrphans`, `TestRecoveryRebuildsDerivedIndex` |
| M-05 | Recovery after commit | A transaction committed before a crash is recovered even if metadata updates were incomplete. | `TestRecoveryRebuildsDerivedIndex` |
| M-06 | Recovery after incomplete transaction | Uncommitted records do not appear in reconstructed metadata. | `TestRecoveryTruncatesIncompleteTrailingTransaction` |
| M-07 | Repeated metadata rebuild | Rebuilding metadata multiple times produces equivalent results. | `TestRecoveryRebuildsDerivedIndex` |
| M-08 | Corrupt authoritative history | Recovery fails explicitly rather than using metadata to conceal corruption. | `TestRecoveryFailsClosedOnCorruption`, `TestValidateRecordStreamRejectsSequenceGap` |
| M-09 | Recovery consistency | All reconstructed metadata agrees with the committed append history. | `TestRecoveryRebuildsDerivedIndex` |
| M-10 | Compaction | Compaction consolidates finalized segments, keeping every record and sequence byte for byte across restart; a segment a Reader still reads is removed only after the Reader releases it. | `TestCompactionPreservesHistory`, `TestCompactionRespectsReaderPins` |

## Layer 4 — Core event-log behavior

Tests exercise event-log domain behavior using the persistence and recovery guarantees established by lower layers.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| L-01 | Append a valid Event | The Event is committed and can be retrieved. | `TestEveryTransactionIsAnOccurrence`, `TestSegmentStoreAppendAndRecover`, `TestValidateTransactionEventOnly` |
| L-02 | Append invalid Event data | Validation fails and no partial data is persisted. | `TestEncodeRecordRejectsSchemaInvalid`, `TestFailureKeepsPrefixAndRejectsQueued`, `TestFailureOfFirstTransactionRejectsSequence`, `TestInvalidTransactionsRollBack`, `TestSegmentStoreValidationFailureWritesNothing`, `TestValidateTransactionRejectsContractViolations` |
| L-03 | Append with a new Channel | Channel and Event are committed atomically. | `TestChannelChangesTravelWithEvents`, `TestSegmentStoreAppendAndRecover`, `TestValidateTransactionChannelEvent` |
| L-04 | Append with invalid Channel data | Neither Channel nor Event is persisted. | `TestInvalidTransactionsRollBack`, `TestSegmentStoreValidationFailureWritesNothing`, `TestValidateTransactionRejectsContractViolations`, `TestValidateTransactionRejectsMixedChannels` |
| L-05 | Event identity | The same Event identity is handled according to the defined identity rules. | `TestCanonicalInputLayout`, `TestCanonicalInputLimits`, `TestDeriveRules`, `TestNewRandom`, `TestSchemaSameShape`, `TestUUIDTextRoundTrip` |
| L-06 | Event occurrences | Repeated occurrences are represented correctly without losing occurrence history. | `TestEveryTransactionIsAnOccurrence`, `TestMultiOccurrenceTransactionRecovers`, `TestTransactionChangingSeveralEvents`, `TestTransactionsBecomeOrderedNotifications`, `TestValidateTransactionMultipleOccurrences` |
| L-07 | Global sequence | Every committed occurrence receives the correct position in global sequence order. | `TestQueuedTransactionsAreGroupCommitted`, `TestSegmentRotationKeepsGlobalSequence`, `TestSegmentStoreAppendAndRecover`, `TestValidateRecordStreamRejectsSequenceGap`, `TestValidateStreamRejectsZeroStart` |
| L-08 | Retrieval by identity | Retrieval returns the correct Event and occurrence history. | `TestRetrievalByIdentity` |
| L-09 | Typed field validation | Supported field types and nullable values are validated and persisted correctly. | `TestCaptureRejectsNonFiniteFloatsAndInvalidUTF8`, `TestDecodeRejectsTypeAndNullabilityMismatch`, `TestFieldValuesRoundTripPreservingTypesAndNullability`, `TestFloatValidation`, `TestPersistedValueValidationEnforcesRanges`, `TestResolveBindsDirectFieldsSortedByName`, `TestResolveSchemaReadsFieldsDeclaration` |
| L-10 | Unsupported field types | Unsupported types are rejected without partial persistence. | `TestCaptureRejectsNonFiniteFloatsAndInvalidUTF8`, `TestFloatValidation`, `TestResolveRejectsInvalidSelections`, `TestResolveRejectsNonStructPointers` |
| L-11 | Concurrent appends | Concurrent operations preserve transaction atomicity and global ordering. | `TestConcurrentAppends`, `TestConcurrentConsumers`, `TestConcurrentTransactions` |
| L-12 | Append followed by restart | Committed Events and their identities are recovered correctly. | `TestReplayThenLiveAcrossRestart`, `TestSegmentStoreAppendAndRecover` |

Event identity and an occurrence of that Event are distinct. Tests must cover both without treating repeated occurrences as duplicate Events or losing their history. Exact identity semantics come from the approved requirements and design.

## Layer 5 — Channel and Reader

Tests verify how each Channel Reader consumes committed global event history, from replay through the live tail. Replay and live delivery form one continuous ordered history without gaps or duplicates at the transition.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| R-01 | Reader initial replay | Reader receives all applicable committed history in global sequence order. | `TestReadOccurrencesBatches`, `TestReadOccurrencesStaysInOneSegment`, `TestReplayThenLiveAcrossRestart` |
| R-02 | Reader starts at live tail | Reader correctly handles an empty history and subsequent appends. | `TestTransactionsBecomeOrderedNotifications` |
| R-03 | Replay transitions to live | No committed occurrence is missed or duplicated at the transition. | `TestReplayThenLiveAcrossRestart` |
| R-04 | Append during replay | Concurrent appends are delivered in global sequence order. | `TestReplayThenLiveAcrossRestart` |
| R-05 | Multiple Channel Readers | Each Reader independently receives its applicable history. | `TestChannelsAreIndependent` |
| R-06 | Independent Reader progress | One slow Reader does not change another Reader's ordering or progress. | `TestChannelsAreIndependent`, `TestCompactionRespectsReaderPins` |
| R-07 | Reader restart | A restarted Reader resumes from the correct pending position. | `TestReplayThenLiveAcrossRestart` |
| R-08 | Heterogeneous Events | The Reader handles different concrete Event types through the common `Event` interface. | `TestHeterogeneousEventsOnOneChannel` |
| R-09 | Snapshot consistency | Delivered Event snapshots remain consistent with the committed state at the defined snapshot boundary. | `TestTransactionsBecomeOrderedNotifications` |
| R-10 | Required decoder not registered | Reader waits for required registration without silently discarding persisted Events. | `TestReplayWaitsForRequiredDecoders` |
| R-11 | Decoder registration | Reader resumes correctly when the required decoder becomes available. | `TestReplayWaitsForRequiredDecoders` |
| R-12 | Unknown persisted Event type | The system does not silently skip an Event it cannot decode. | `TestDecodeRejectsTypeAndNullabilityMismatch`, `TestUndecodableOccurrenceIsFatal` |
| R-13 | Reader terminal error | A terminal Reader failure is isolated to that Reader. | `TestDeliveryRetryExhaustionTerminatesOnlyThatChannel` |
| R-14 | Wake-up coalescing | Missing or coalesced wake-up hints cannot cause missed committed history. | `TestBurstOfCommitsDeliversEveryOccurrence` |

Wake-up notifications are hints only. The committed append history remains authoritative, so a missed wake-up cannot mean a missed Event.

## Layer 6 — Notification delivery

Tests verify delivery through the approved public Channel interface, `Notifications() <-chan Event`, including ordering, retry, bounded memory, and backpressure.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| N-01 | Successful notification | Committed Event occurrences are delivered to the consumer. | `TestTransactionsBecomeOrderedNotifications` |
| N-02 | FIFO delivery | Notifications preserve the correct occurrence order. | `TestTransactionsBecomeOrderedNotifications` |
| N-03 | Heterogeneous notification | Different concrete Event types are delivered through `Event`. | `TestHeterogeneousEventsOnOneChannel` |
| N-04 | Slow consumer | Slow consumption does not block persistence. | `TestBackpressureBoundsBufferWithoutStallingPersistence` |
| N-05 | Full pending buffer | Reader waits when its finite buffer is full and resumes when capacity becomes available. | `TestBackpressureBoundsBufferWithoutStallingPersistence` |
| N-06 | Bounded memory | Pending notification memory remains bounded under sustained consumer backpressure. | `TestBackpressureBoundsBufferWithoutStallingPersistence` |
| N-07 | Temporary delivery failure | The same pending occurrence is retried. | `TestDeliveryRetriesSameOccurrence` |
| N-08 | Retry success | Successful retry resumes normal FIFO delivery. | `TestDeliveryRetriesSameOccurrence` |
| N-09 | Retry exhaustion | The affected Channel Reader terminates and reports its failure through `Errors()`. | `TestConsumerClosedStreamIsDeliveryFailure`, `TestDeliveryRetryExhaustionTerminatesOnlyThatChannel` |
| N-10 | Retry ordering | Later occurrences cannot overtake the occurrence being retried. | `TestDeliveryRetriesSameOccurrence` |
| N-11 | Recovery of pending notifications | Previously committed but undelivered occurrences are delivered before newer ones. | `TestProcessTerminationAndRecovery` |
| N-12 | Independent notification streams | Failure or backpressure in one Channel does not stop other Channel Readers. | `TestChannelsAreIndependent` |
| N-13 | Consumer crash boundary | Tests demonstrate the documented possibility of duplicate processing around a crash, without claiming exactly-once delivery. | `TestProcessTerminationAndRecovery` |
| N-14 | Error reporting | Fatal delivery errors are reported best-effort, with the first fatal error retained internally. | `TestDeliveryRetryExhaustionTerminatesOnlyThatChannel`, `TestRejectionPausesUntilReceived` |

The notification stream is not an acknowledgement mechanism. A successful send does not prove that the consumer processed or persisted the Event. Exactly-once consumer processing is not guaranteed. Retry limits, backoff, and pending-buffer capacity remain internal implementation/test policy, not public configuration.

## Layer 7 — Runtime lifecycle

Tests verify process-lifetime runtime ownership, initialization, concurrent use, caller-scoped cancellation, and recovery after process termination.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| RT-01 | Runtime initialization | Runtime initializes successfully and establishes the required resources. | `TestProcessConfigContract` |
| RT-02 | Configuration validation | Invalid configuration is rejected without leaving partially initialized runtime state. | `TestPreparationRejectsInvalidArguments`, `TestProcessConfigContract`, `TestWebStorageDescriptor` |
| RT-03 | Repeated configuration | Configuration calls follow the approved configuration contract. | `TestProcessConfigContract` |
| RT-04 | Concurrent preparation | Concurrent `PrepareLog` calls safely obtain the appropriate runtime instances. | `TestPreparationReusesLiveInstances`, `TestSchemaConflict`, `TestSchemaSameShape` |
| RT-05 | Preparation cancellation | Cancelling a caller's Context stops that caller's preparation or wait without cancelling shared runtime workers. | `TestCallerContextDoesNotOwnRuntime` |
| RT-06 | Runtime resource ownership | Shared runtime resources remain owned by the process and are not tied to an individual preparation caller. | `TestCallerContextDoesNotOwnRuntime`, `TestStorageLockIsExclusive` |
| RT-07 | Process-lifetime workers | Cancelling or completing one caller's Context does not stop shared append, Reader, or delivery workers. | `TestCallerContextDoesNotOwnRuntime` |
| RT-08 | Process termination during append | An incomplete trailing transaction is discarded from its beginning during recovery; no partial transaction is exposed. | `TestHelperProcess`, `TestProcessTerminationAndRecovery`, `TestRecoveryTruncatesIncompleteTrailingTransaction` |
| RT-09 | Pending delivery after process termination | Committed undelivered occurrences still present in the authoritative append log are recovered and delivered before newer occurrences on restart. | `TestHelperProcess`, `TestProcessTerminationAndRecovery` |
| RT-10 | Delivery crash window | Tests permit duplicate consumer delivery around process termination and do not claim exactly-once processing. | `TestHelperProcess`, `TestProcessTerminationAndRecovery` |
| RT-11 | No graceful process-exit contract | No library-managed process-exit hook, signal handler, graceful drain, final sync, or stream-closure guarantee is required. | `TestProcessTerminationAndRecovery` |
| RT-12 | Independent Reader failure | A failed Channel Reader does not cause unrelated Readers to fail. | `TestDeliveryRetryExhaustionTerminatesOnlyThatChannel`, `TestProcessTerminationAndRecovery` |
| RT-13 | Repeated process lifetimes | Repeated process starts and recovery do not leak persistent state or corrupt committed history. | `TestHelperProcess`, `TestProcessTerminationAndRecovery` |

These tests must exercise the process-lifetime contract. They must not introduce a public shutdown method, configurable shutdown timeout, process-wide signal interception, or new consumer-facing cancellation mechanism. Process termination is tested through subprocess boundaries rather than an in-process runtime shutdown API.

## Layer 8 — Public API and end-to-end integration

Tests verify that consumers can use the library through its approved public API and that all lower layers work together. End-to-end tests complement, but do not replace, lower-layer tests.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| API-01 | Public API compilation | A consumer can compile against the approved public API. | `Example`, `TestPublicAPIIsApproved` |
| API-02 | Configuration | Consumer can configure storage using the approved `Config(options ...Option) error` API. | `TestProcessConfigContract` |
| API-03 | PrepareLog | Consumer can prepare concrete Event and Channel types using the approved generic API. | `TestPreparationRejectsInvalidArguments`, `TestResolveSchemaReadsFieldsDeclaration`, `TestSchemaConflict`, `TestTransactionsBecomeOrderedNotifications` |
| API-04 | Channel interface | Consumer can receive notifications through `Notifications() <-chan Event`. | `TestTransactionsBecomeOrderedNotifications` |
| API-05 | Error interface | Consumer can receive typed, distinguishable errors through `Errors() <-chan *ChannelError`. | `TestChannelErrorMessage`, `TestRejectionPausesUntilReceived` |
| API-06 | Concrete Event types | Consumer receives concrete Event values through the common Event interface. | `TestTransactionsBecomeOrderedNotifications` |
| API-07 | Multiple Channels | Consumer can use multiple independent Channels in one runtime. | `TestChannelsAreIndependent` |
| API-08 | Append and replay | Consumer appends Events, restarts the runtime, and receives the committed history. | `TestProcessTerminationAndRecovery`, `TestReplayThenLiveAcrossRestart` |
| API-09 | Replay and live continuity | Consumer receives historical and newly committed Events in the correct order without gaps or duplicates during normal replay-to-live progression; crash-window duplicates remain permitted by the delivery contract. | `TestProcessTerminationAndRecovery`, `TestReplayThenLiveAcrossRestart` |
| API-10 | Concurrent consumers | Multiple consumers operate concurrently without violating the approved guarantees. | `TestConcurrentConsumers` |
| API-11 | Recovery after process termination | Consumer can restart after an abrupt process termination and recover committed history. | `TestHelperProcess`, `TestProcessTerminationAndRecovery` |
| API-12 | Platform integration | The same public workflows work on Linux and Windows. | `TestProcessConfigContract`, `TestProcessTerminationAndRecovery` |
| API-13 | Public API stability | No unapproved public API changes, callbacks, handles, or lifecycle controls are introduced. | `Example`, `TestPublicAPIIsApproved` |

End-to-end tests use actual consumer-defined Event and Channel types, not only internal test types.

## Layer 9 — Multi-device operation and storage that refuses writes

Tests verify the multi-device requirements (D-056 to D-075) on local storage, with several devices sharing one storage directory. They build on Layers 1 to 8. Each scenario names the tests that cover it.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| MD-01 | Device and log identity | A device generates its identity once and writes only under `devices/{deviceID}/`; `log.json` is created once and every device uses the same log identity. | `TestEventLogOnDrive`, `TestLayoutCreatesIdentitiesOnce`, `TestNewRandom` |
| MD-02 | Corrupt or lost identity | Unreadable `device.json` or `log.json` fails closed and is never regenerated over an existing file; lost device state makes a new device with a new folder. | `TestCorruptIdentityFailsClosed`, `TestLostDeviceStateMakesANewDevice` |
| MD-03 | Causal metadata | Every Event record carries the writing device, the Channel's version vector, and a clock reading; they survive restart. | `TestCausalStateSurvivesRestart`, `TestEventsCarryCausalMetadata` |
| MD-04 | Inconsistent own causal metadata | Recovery of the device's own log fails closed when an occurrence names another device, skips or repeats a count, or has a clock reading not after the previous one. | `TestRecoveryRejectsInconsistentCausalMetadata` |
| MD-05 | Monotonic clock | Clock readings strictly increase even when the wall clock steps back, and continue after the last reading on restart. | `TestCausalStateSurvivesRestart`, `TestClockContinuesAfterLastReading`, `TestClockCounterOverflow`, `TestClockIsMonotonic`, `TestClockObserve` |
| MD-06 | Causal delivery | If a device had delivered occurrence X before writing Y, every device delivers X before Y; Y is not reported as a conflict. | `TestClockObserve`, `TestOtherDevicesOccurrencesAreDelivered` |
| MD-07 | Concurrent changes | Changes to one logical Event made on two devices without knowledge of each other are all kept and delivered, and each device reports one `ConcurrentChange` naming both occurrences, the current state first. Nothing is rejected or paused. | `TestConcurrentChangesConverge` |
| MD-08 | Deterministic convergence | Every device, including a new one and a restarted one, settles on the same current state and replays the occurrences in the same order. | `TestCompare`, `TestConcurrentChangesConverge`, `TestConcurrentChangesConvergeLiveInstances` |
| MD-09 | Remote changes reach live instances | Another device's commit sets the local live Event and Channel to the converged state, without persisting anything; local transactions start from it. | `TestConcurrentChangesConvergeLiveInstances`, `TestLiveInstancesTakeOtherDevicesChanges` |
| MD-10 | Own deliveries never roll back live state | Delivery of this device's own older occurrence never replaces a later local change. | `TestOwnDeliveriesKeepLaterLocalChanges` |
| MD-11 | Live state after restart | After a restart, live instances hold the persisted current state instead of constructor values, whether prepared before or after replay reaches them. | `TestLiveInstancesTakePersistedStateAfterRestart` |
| MD-12 | Identity never rewritten | Applying the converged state never writes an identity field and never races with identity reads. | `TestConvergedStateNeverRacesWithIdentityReads`, `TestConvergedStateNeverWritesIdentity` |
| MD-13 | Reading other devices' logs | Other devices' logs are read without repair; an incomplete trailing transaction there is not yet committed; a refresh reads only new bytes. | `TestDevicesReadEachOthersLogs`, `TestEventLogOnDrive`, `TestOtherDeviceIncompleteTransactionIsNotCommitted`, `TestRefreshReadsOnlyNewBytes` |
| MD-14 | Positions across compaction | Positions in another device's log stay valid after that device compacts. | `TestEventLogOnDrive`, `TestOtherDevicePositionsSurviveCompaction` |
| MD-15 | Damaged log of another device | This device still opens; the other log's valid prefix is kept and the rest is missing history. This device's own log still fails closed. | `TestOtherDeviceDamageKeepsReadablePrefix` |
| MD-16 | Missing history | Occurrences depending on missing history are held, never skipped; `HistoryMissing` is reported once per affected Channel naming the device; unrelated occurrences keep flowing; delivery resumes in order when the history returns. | `TestDependentsWaitForMissingHistory` |
| MD-17 | Delivered counts | Delivered occurrences of other devices are counted in this device's later version vectors. | `TestDeliveredOccurrencesAreCounted`, `TestOtherDevicesOccurrencesAreDelivered` |
| WP-01 | Storage refuses writes at start | The store opens read-only: it writes nothing, takes no lock, leaves an incomplete trailing transaction in place, and still reads other devices' logs. | `TestReadOnlyDeviceReadsOtherDevices`, `TestReadOnlyDirectory`, `TestReadOnlyFreshStorageIsEmpty`, `TestReadOnlyStorageLeavesIncompleteTransaction`, `TestReadOnlyStorageOpensForReading`, `TestViewerDeviceOnDrive` |
| WP-02 | Transactions on refused storage | A transaction that changes nothing is accepted; one that changes an Event is rolled back and refused with `WriteNotPermitted` carrying the attempted Events, under the prefix rule. Replay and notifications continue. | `TestStorageRefusingWritesRefusesChanges` |
| WP-03 | Writes refused while running | The failing commit reports `CommitFailed` with the permission cause; later changes are refused with `WriteNotPermitted` until the next start. | `TestWriteRefusedWhileRunning`, `TestWriteRefusedWhileRunningSwitchesToWriteNotPermitted` |
| WP-04 | Permission crosses the file-system boundary | A permission error from the backend reaches `internal/storage` as `fs.ErrPermission`. | `TestOSBackendReadOnlyFile`, `TestPermissionErrorCrossesTheBoundary`, `TestViewerIsRefusedWrites` |

## Layer 10 — Web storage (approved, partly built)

Tests verify `Web` storage with the Google Drive provider (D-061 to D-081) against the in-process Google services emulator. No automated test calls real Google services. These scenarios are the acceptance criteria for the unbuilt parts listed in [architecture.md](architecture.md#multi-device-operation).

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| WS-01 | Configure web storage | `WithStorage(Web{SettingsFile, DeviceStateDirectory})` is accepted; a missing or invalid settings file, an unknown provider, or a taken sign-in port fails with a clear error. | — |
| WS-02 | First sign-in | Without a valid sign-in, `PrepareLog` returns `*AuthorizationRequired` with a URL and a `Completed` channel; after sign-in completes, calling `PrepareLog` again succeeds. | — |
| WS-03 | Expired sign-in while running | Each Channel reports one `AuthorizationRequired`; transactions sent while signed out are rejected with that kind under the prefix rule; Readers resume by themselves after sign-in. | — |
| WS-04 | Folder not shared | A device whose account cannot see the owner's folder is rejected at start with a "not shared" error; only the owner's devices may create the folder. | `TestRootFolderFoundByTagAndOwner` |
| WS-05 | Viewer | A Viewer's device behaves as storage that refuses writes (WP-01 to WP-03) and creates no device folder and no board entry. | `TestViewerDeviceOnDrive`, `TestViewerIsRefusedWrites` |
| WS-06 | Folder and duplicate names | The `eventlog` folder is found by tag and owner, with IDs cached; when two devices create the same name, every device uses the oldest and one log identity. | `TestDuplicateNamesOldestWins`, `TestEventLogOnDrive`, `TestRacingCreatesKeepOneFile`, `TestCreateReconciliationBounded`, `TestRootFolderFoundByTagAndOwner`, `TestRacingFolderCreatesKeepOneFolder` |
| WS-07 | Ownership handover | A file a non-owner device creates is offered to the owner and accepted by an owner's device on a change event or at start; afterwards the writer can still write it but cannot trash or delete it. | `TestOwnershipHandover` |
| WS-08 | Cross-device change notification | A commit on one device wakes the affected Channel Readers on other online devices without polling. | — |
| WS-09 | Change events unavailable | When Firebase is unavailable or over the free-plan limits, devices keep committing, each Channel reports one `ChangeEventsUnavailable`, and other devices' changes are seen at the next start. | — |
| WS-10 | Sharing by group, domain, or link | Such an account keeps Drive access but gets `ChangeEventsUnavailable` with a cause asking for sharing by email address. | — |
| WS-11 | Board access follows sharing | The members list is synced from Drive permissions by owner devices; writers write only their own board entries, readers only read, others are refused. | `TestReadsAndWrites` |
| WS-12 | Compaction on Drive | Replaced segments move to the Drive trash, and reads already in progress on other devices finish. | `TestEventLogOnDrive`, `TestRemoveMovesToTrashAndReadsFinish`, `TestTrashedFileRemainsReadableBySharedEditor` |
| WS-13 | Provider isolation | The core tests pass unchanged against the local backend, and no core package imports a provider package. | — |
| WS-14 | Emulator independence | Service clients are tested against the emulator by changing only service addresses, and the emulator imports only the standard library. | `TestEmulatorImportsOnlyTheStandardLibrary` |
| WS-15 | Change board events | A device streaming the change board (`/eventlog/{logID}/devices`) receives first a change event for every current entry, then one for each entry written while the stream is open, whether put whole or patched in; deleted and malformed entries yield no event. | `TestBoardStreamsCatchUpThenChanges` |
| WS-16 | Change board refused or ended | A board stream the database refuses (switched off, over the plan's limits, or not shared with the account) is reported as `ErrChangeEventsUnavailable`; the stream ends, and its end is reported, when the connection drops, the ID token expires, the rules stop allowing the read, or the caller cancels. | `TestBoardRefusedIsUnavailable`, `TestBoardStreamEnds`, `TestBoardStreamStopsOnCancel` |
| WS-17 | Google sign-in client | `internal/googleauth` reads the client file, builds the authorization URL with PKCE, exchanges the code for tokens including the Google ID token, refreshes them, and reports refusals and the seven-day Testing-status expiry. | `TestAuthorizationURL`, `TestReadClientFile`, `TestReapprovalAfterSevenDays`, `TestSignInAndRefresh`, `TestSignInRefusals` |
| WS-18 | Drive client | `internal/drive` creates, reads (whole and ranged), replaces, renames, moves, trashes, and lists files across pages, shares and transfers ownership, and decodes Drive errors with their reason. | `TestErrorsCarryTheReason`, `TestFileCalls`, `TestListFollowsPages`, `TestPermissionCalls`, `TestTrashedFileRemainsReadableBySharedEditor` |
| WS-19 | Firebase client | `internal/firebase` exchanges a Google ID token for a session and refreshes it, reads, writes, merges, and deletes database locations, streams a location, and reports refusals, `auth_revoked`, and a switched-off database. | `TestReadsAndWrites`, `TestSessions`, `TestStream`, `TestStreamAuthRevoked`, `TestUnavailable` |
| WS-20 | Emulator fidelity | The Google services emulator answers as the official contracts specify, for every behavior the service clients and backend rely on: Drive files, sharing, ownership, trash, OAuth, Firebase sessions, database rules, streams, limits, call statistics, and restart. | `TestAccessTokenExpiresAfterAnHour`, `TestCallsAreCountedPerAccountAndCall`, `TestCodeExchangeChecksTheRequest`, `TestConnectionLimit`, `TestCreatorOwnsFiles`, `TestDatabaseCallsAreCounted`, `TestDatabaseIsLockedUntilRulesAreInstalled`, `TestDatabaseSurvivesRestart`, `TestDatabaseSwitchedOff`, `TestDatabaseWrites`, `TestDriveNeedsTheFullDriveScope`, `TestDroppedStreamsReconnect`, `TestEmulatorImportsOnlyTheStandardLibrary`, `TestFirebaseExchangesGoogleSignIn`, `TestFirebaseTokenRefresh`, `TestFolderFoundByTagAndOwner`, `TestGoogleIDTokenWithOpenIDScope`, `TestLargeContentNeedsResumableUpload`, `TestLatencyIsAddedToEveryCall`, `TestListingPagesAndRefusals`, `TestOwnershipHandover`, `TestOwnershipTransferNeedsAcknowledgement`, `TestOwnershipTransferRefusals`, `TestRangedReads`, `TestRefreshTokenExpiresSevenDaysAfterConsent`, `TestRenameAndMove`, `TestRestartKeepsTheState`, `TestRolesAreInheritedFromTheFolder`, `TestSecurityRules`, `TestSharingThroughTheAPI`, `TestSignInIssuesTokens`, `TestSignInRefusesAccountsNotListedAsTestUsers`, `TestStreamAuthRevokedWhenTokenExpires`, `TestStreamCancelledWhenAccessIsRemoved`, `TestStreamEvents`, `TestStreamIsRedirected`, `TestStreamKeepAlive`, `TestTrashedFilesStayReadableByID`, `TestUnsharedFolderIsNotFound`, `TestUploadsReplaceTheWholeContent`, `TestViewerIsRefusedWrites` |
| WS-21 | Drive file contract | The file-system boundary's file contract holds on Drive through the server: idempotent folders, exclusive create, ordered appends returning the new size, whole and ranged reads by any device, truncate, sync, replace as one atomic revision, rename to a new name, rename over an existing target without the target ever missing, remove to the trash, and listing one entry per name. | `TestFileContractOnDrive` |
| WS-22 | Event log on Drive | The store runs with its device state on local storage and its log on Drive: two devices starting together share one log identity, read each other's logs after a refresh, compact with replaced segments moved to the trash, and recover their own history after a restart. | `TestEventLogOnDrive` |

The change board source (`internal/changeboard`) covers WS-15 and WS-16 against the emulator through the file-system server and client. The service clients and emulator already exist, so WS-14 is partly covered now (`TestEmulatorImportsOnlyTheStandardLibrary` and the client tests in `internal/googleauth`, `internal/drive`, and `internal/firebase`).
## Repository checks

Tests verify the checks that enforce the repository's own rules. They are not product behavior, so they sit outside the layers above; they run in the normal test suite.

| ID | Scenario | Pass condition | Tests |
|---|---|---|---|
| RC-01 | Allowed comments pass | The comment check accepts `//go:` directives, reference lines to markdown documents and headings that exist, and the one-line ID comments of test and benchmark functions whose IDs exist; in scripts, the `#!` line and reference lines. | `TestAllowedCommentsPass` |
| RC-02 | Other comments fail | The comment check rejects every other comment: doc, inline, trailing, and block comments in Go, ID lines anywhere but on a test or benchmark function or with a description, and full-line comments and docstrings in scripts; comments inside string literals are not mistaken for comments. | `TestOtherCommentsFail` |
| RC-03 | Broken references and unknown IDs fail | A reference to a missing document or heading, and an ID line naming an acceptance, decision, or benchmark ID that does not exist, are rejected; heading anchors follow GitHub's slugs, including the suffix of a repeated heading. | `TestBrokenReferencesAndUnknownIDsFail` |
| RC-04 | Call graph tool verified | The test suite verifies that the pinned call graph tool reports exactly the known calls of the probe program for Linux and Windows: direct, deferred, concurrent, and generic calls, a call through an interface, a function-value callback, and a method value, without the decoy that only a coarser analysis would add; otherwise the test fails. | `TestCallgraphToolRegression`, `TestProbeComparison` |
| RC-05 | Package graph computed from the code | Every package discovered by `go list` for Linux or Windows is retained in the computed graph, including packages with no dependency edges. Dependencies come from source: calls of generated package initializers are ignored; direct calls, calls through interfaces of the module, and function-value calls are told apart; imports used only for types are marked; calls whose target comes from outside the module, disk, program, and network access are found; calls the analysis cannot resolve precisely, and unreviewed calls into packages that can reach the disk, are emitted as review warnings. | `TestBuildGraph`, `TestDynamicSites`, `TestFunctionNames` |
| RC-06 | Diagram represents and lays out the computed graph | The SVG contains every discovered package, including packages with no dependency edges, and records every package node and dependency edge with its kinds. Diagram parsing and comparison detect missing or extra nodes, missing or extra dependencies, incorrect kinds, and planned edges that are already present in code. Layout is derived solely from graph relationships: strongly connected components remain visible and are identified, topological depths establish the hierarchy, and ordering passes reduce crossings without package-specific configuration. | `TestDiagramIncludesUnconnectedPackages`, `TestDiagramComparison`, `TestLayoutDerivesDepthAndCyclesFromEdges`, `TestDiagramRendersDependencyMatrix` |

## Test execution and evidence

- Implement and run tests from Layer 1 upward. A higher layer must not be used to mask a failure in a lower layer.
- Exercise actual interruption boundaries where relevant, including process termination during append, after commit but before derived metadata is fully updated, and during compaction.
- Repeat recovery after interruption to establish that recovery is stable and idempotent.
- Run the platform-specific storage and integration cases on both supported operating systems: Linux and Windows.
- Keep test-only fault injection and process termination controls out of the public API.
- Record test commands, platform, outcomes, and relevant failure evidence in [commands.md](commands.md).
