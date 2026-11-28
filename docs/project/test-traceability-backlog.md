# Test traceability backlog

Tests that do not yet name the acceptance scenario they verify, as the [Testing Standard](../standards/testing.md#obligations-for-every-test) requires and [testing-strategy.md](testing-strategy.md#test-traceability) defines. `scripts/check-test-ids.sh` enforces this list in CI: a non-compliant test missing from it fails the check, and so does an entry for a test that now complies or no longer exists.

**Rule for this list:** entries are only removed, never added. A new or changed test must comply. The only exception is a new test for a planned scenario that acceptance.md does not yet define; add it here classified as *Missing coverage* in the same commit that adds the test, and add the scenario before the feature is called built.

**End condition:** the list is empty. Each entry is cleared by adding the ID to the test's comment, by adding a missing scenario to acceptance.md, or by removing a test that is out of scope.

**Classifications:**

- *Traced in acceptance.md*: acceptance.md already names this test for a scenario; add that ID to the test's comment.
- *Missing coverage*: the behavior has no scenario; add one to acceptance.md.
- *Unclassified*: written before the rule (2026-11-28); classify it when the test or its component is next changed.

| File | Test | Classification |
|---|---|---|
| `declaredschema_test.go` | `TestResolveSchemaReadsFieldsDeclaration` | Unclassified |
| `internal/causal/hlc_test.go` | `TestClockContinuesAfterLastReading` | Traced in acceptance.md: MD-05 |
| `internal/causal/hlc_test.go` | `TestClockCounterOverflow` | Unclassified |
| `internal/causal/hlc_test.go` | `TestClockIsMonotonic` | Traced in acceptance.md: MD-05 |
| `internal/causal/hlc_test.go` | `TestClockObserve` | Traced in acceptance.md: MD-05 |
| `internal/causal/hlc_test.go` | `TestCompare` | Unclassified |
| `internal/drive/drive_test.go` | `TestErrorsCarryTheReason` | Unclassified |
| `internal/drive/drive_test.go` | `TestFileCalls` | Unclassified |
| `internal/drive/drive_test.go` | `TestListFollowsPages` | Unclassified |
| `internal/drive/drive_test.go` | `TestPermissionCalls` | Unclassified |
| `internal/drive/drive_test.go` | `TestTrashedFileRemainsReadableBySharedEditor` | Unclassified |
| `internal/fieldschema/schema_test.go` | `TestResolveBindsDirectFieldsSortedByName` | Unclassified |
| `internal/fieldschema/schema_test.go` | `TestResolveRejectsInvalidSelections` | Unclassified |
| `internal/fieldschema/schema_test.go` | `TestResolveRejectsNonStructPointers` | Unclassified |
| `internal/fieldschema/schema_test.go` | `TestSchemaSameShape` | Unclassified |
| `internal/fieldschema/value_test.go` | `TestCaptureRejectsNonFiniteFloatsAndInvalidUTF8` | Unclassified |
| `internal/fieldschema/value_test.go` | `TestDecodeRejectsTypeAndNullabilityMismatch` | Unclassified |
| `internal/fieldschema/value_test.go` | `TestPersistedValueValidationEnforcesRanges` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestChangeEventStream` | Missing coverage: no scenario covers the file-system `/events` transport |
| `internal/filesystem/contract_test.go` | `TestChangeEventsUnavailableOnLocalBackend` | Missing coverage: no scenario covers the file-system `/events` transport |
| `internal/filesystem/contract_test.go` | `TestCreateAppendReadTruncateSync` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestOwnershipLock` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestParseRange` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestReplaceRenameRemoveList` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestServerRejectsBadRequests` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestSingleHTTP2Connection` | Unclassified |
| `internal/filesystem/contract_test.go` | `TestSubClient` | Unclassified |
| `internal/filesystem/permission_test.go` | `TestOSBackendReadOnlyFile` | Traced in acceptance.md: WP-04 |
| `internal/filesystem/permission_test.go` | `TestPermissionErrorCrossesTheBoundary` | Traced in acceptance.md: WP-04 |
| `internal/firebase/firebase_test.go` | `TestReadsAndWrites` | Unclassified |
| `internal/firebase/firebase_test.go` | `TestSessions` | Unclassified |
| `internal/firebase/firebase_test.go` | `TestStream` | Unclassified |
| `internal/firebase/firebase_test.go` | `TestStreamAuthRevoked` | Unclassified |
| `internal/firebase/firebase_test.go` | `TestUnavailable` | Unclassified |
| `internal/googleauth/googleauth_test.go` | `TestAuthorizationURL` | Unclassified |
| `internal/googleauth/googleauth_test.go` | `TestReadClientFile` | Unclassified |
| `internal/googleauth/googleauth_test.go` | `TestReapprovalAfterSevenDays` | Unclassified |
| `internal/googleauth/googleauth_test.go` | `TestSignInAndRefresh` | Unclassified |
| `internal/googleauth/googleauth_test.go` | `TestSignInRefusals` | Unclassified |
| `internal/googletest/drive_test.go` | `TestCreatorOwnsFiles` | Unclassified |
| `internal/googletest/drive_test.go` | `TestFolderFoundByTagAndOwner` | Unclassified |
| `internal/googletest/drive_test.go` | `TestLargeContentNeedsResumableUpload` | Unclassified |
| `internal/googletest/drive_test.go` | `TestListingPagesAndRefusals` | Unclassified |
| `internal/googletest/drive_test.go` | `TestRangedReads` | Unclassified |
| `internal/googletest/drive_test.go` | `TestRenameAndMove` | Unclassified |
| `internal/googletest/drive_test.go` | `TestRolesAreInheritedFromTheFolder` | Unclassified |
| `internal/googletest/drive_test.go` | `TestTrashedFilesStayReadableByID` | Unclassified |
| `internal/googletest/drive_test.go` | `TestUnsharedFolderIsNotFound` | Unclassified |
| `internal/googletest/drive_test.go` | `TestUploadsReplaceTheWholeContent` | Unclassified |
| `internal/googletest/drive_test.go` | `TestViewerIsRefusedWrites` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestConnectionLimit` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestDatabaseCallsAreCounted` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestDatabaseIsLockedUntilRulesAreInstalled` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestDatabaseSurvivesRestart` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestDatabaseSwitchedOff` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestDatabaseWrites` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestDroppedStreamsReconnect` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestFirebaseExchangesGoogleSignIn` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestFirebaseTokenRefresh` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestGoogleIDTokenWithOpenIDScope` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestSecurityRules` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestStreamAuthRevokedWhenTokenExpires` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestStreamCancelledWhenAccessIsRemoved` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestStreamEvents` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestStreamIsRedirected` | Unclassified |
| `internal/googletest/firebase_test.go` | `TestStreamKeepAlive` | Unclassified |
| `internal/googletest/oauth_test.go` | `TestAccessTokenExpiresAfterAnHour` | Unclassified |
| `internal/googletest/oauth_test.go` | `TestCodeExchangeChecksTheRequest` | Unclassified |
| `internal/googletest/oauth_test.go` | `TestDriveNeedsTheFullDriveScope` | Unclassified |
| `internal/googletest/oauth_test.go` | `TestRefreshTokenExpiresSevenDaysAfterConsent` | Unclassified |
| `internal/googletest/oauth_test.go` | `TestSignInIssuesTokens` | Unclassified |
| `internal/googletest/oauth_test.go` | `TestSignInRefusesAccountsNotListedAsTestUsers` | Unclassified |
| `internal/googletest/permissions_test.go` | `TestOwnershipHandover` | Unclassified |
| `internal/googletest/permissions_test.go` | `TestOwnershipTransferNeedsAcknowledgement` | Unclassified |
| `internal/googletest/permissions_test.go` | `TestOwnershipTransferRefusals` | Unclassified |
| `internal/googletest/permissions_test.go` | `TestSharingThroughTheAPI` | Unclassified |
| `internal/googletest/stats_test.go` | `TestCallsAreCountedPerAccountAndCall` | Unclassified |
| `internal/googletest/stats_test.go` | `TestLatencyIsAddedToEveryCall` | Unclassified |
| `internal/googletest/stats_test.go` | `TestRestartKeepsTheState` | Unclassified |
| `internal/googletest/stdlib_test.go` | `TestEmulatorImportsOnlyTheStandardLibrary` | Unclassified |
| `internal/identity/identity_test.go` | `TestCanonicalInputLayout` | Unclassified |
| `internal/identity/identity_test.go` | `TestCanonicalInputLimits` | Unclassified |
| `internal/identity/identity_test.go` | `TestNewRandom` | Unclassified |
| `internal/identity/uuid_test.go` | `TestUUIDTextRoundTrip` | Unclassified |
| `internal/record/record_test.go` | `TestDecodeRecordRejectsMalformedAndUnsupported` | Unclassified |
| `internal/record/record_test.go` | `TestEncodeDecodeRecord` | Unclassified |
| `internal/record/record_test.go` | `TestEncodeRecordRejectsSchemaInvalid` | Unclassified |
| `internal/record/record_test.go` | `TestRecordFramer` | Unclassified |
| `internal/record/record_test.go` | `TestRecordFramerEmptyFrame` | Unclassified |
| `internal/record/record_test.go` | `TestRecordFramerIncompleteTail` | Unclassified |
| `internal/record/schema_test.go` | `TestRecordSchemaValidator` | Unclassified |
| `internal/record/schema_test.go` | `TestRecordSchemaValidatorRejectsUnknownKind` | Unclassified |
| `internal/record/stream_test.go` | `TestValidateRecordStreamCommittedTransactions` | Unclassified |
| `internal/record/stream_test.go` | `TestValidateRecordStreamIdentifiesIncompleteTransactionStart` | Unclassified |
| `internal/record/stream_test.go` | `TestValidateRecordStreamRejectsCommitWithoutRecords` | Unclassified |
| `internal/record/stream_test.go` | `TestValidateRecordStreamRejectsSequenceGap` | Unclassified |
| `internal/record/stream_test.go` | `TestValidateStreamRejectsZeroStart` | Unclassified |
| `internal/record/transaction_test.go` | `TestValidateTransactionChannelEvent` | Unclassified |
| `internal/record/transaction_test.go` | `TestValidateTransactionEventOnly` | Unclassified |
| `internal/record/transaction_test.go` | `TestValidateTransactionMultipleOccurrences` | Unclassified |
| `internal/record/transaction_test.go` | `TestValidateTransactionRejectsContractViolations` | Unclassified |
| `internal/record/transaction_test.go` | `TestValidateTransactionRejectsMixedChannels` | Unclassified |
| `internal/storage/causal_test.go` | `TestCausalStateSurvivesRestart` | Traced in acceptance.md: MD-03 |
| `internal/storage/causal_test.go` | `TestEventsCarryCausalMetadata` | Traced in acceptance.md: MD-03 |
| `internal/storage/causal_test.go` | `TestRecoveryRejectsInconsistentCausalMetadata` | Traced in acceptance.md: MD-04 |
| `internal/storage/delivered_test.go` | `TestDeliveredOccurrencesAreCounted` | Traced in acceptance.md: MD-17 |
| `internal/storage/layout_test.go` | `TestCorruptIdentityFailsClosed` | Traced in acceptance.md: MD-02 |
| `internal/storage/layout_test.go` | `TestLayoutCreatesIdentitiesOnce` | Traced in acceptance.md: MD-01 |
| `internal/storage/layout_test.go` | `TestLostDeviceStateMakesANewDevice` | Traced in acceptance.md: MD-02 |
| `internal/storage/otherdevices_test.go` | `TestDevicesReadEachOthersLogs` | Traced in acceptance.md: MD-13 |
| `internal/storage/otherdevices_test.go` | `TestOtherDeviceDamageKeepsReadablePrefix` | Traced in acceptance.md: MD-15 |
| `internal/storage/otherdevices_test.go` | `TestOtherDeviceIncompleteTransactionIsNotCommitted` | Traced in acceptance.md: MD-13 |
| `internal/storage/otherdevices_test.go` | `TestOtherDevicePositionsSurviveCompaction` | Traced in acceptance.md: MD-14 |
| `internal/storage/otherdevices_test.go` | `TestReadOnlyDeviceReadsOtherDevices` | Traced in acceptance.md: WP-01 |
| `internal/storage/otherdevices_test.go` | `TestRefreshReadsOnlyNewBytes` | Traced in acceptance.md: MD-13 |
| `internal/storage/permission_test.go` | `TestReadOnlyDirectory` | Traced in acceptance.md: WP-01 |
| `internal/storage/permission_test.go` | `TestReadOnlyFreshStorageIsEmpty` | Traced in acceptance.md: WP-01 |
| `internal/storage/permission_test.go` | `TestReadOnlyStorageLeavesIncompleteTransaction` | Traced in acceptance.md: WP-01 |
| `internal/storage/permission_test.go` | `TestReadOnlyStorageOpensForReading` | Traced in acceptance.md: WP-01 |
| `internal/storage/permission_test.go` | `TestWriteRefusedWhileRunning` | Traced in acceptance.md: WP-03 |
| `internal/storage/store_test.go` | `TestCompactionPreservesHistory` | Unclassified |
| `internal/storage/store_test.go` | `TestCompactionRespectsReaderPins` | Unclassified |
| `internal/storage/store_test.go` | `TestMissingManifestRecovery` | Unclassified |
| `internal/storage/store_test.go` | `TestMultiOccurrenceTransactionRecovers` | Unclassified |
| `internal/storage/store_test.go` | `TestReadOccurrencesBatches` | Unclassified |
| `internal/storage/store_test.go` | `TestReadOccurrencesStaysInOneSegment` | Unclassified |
| `internal/storage/store_test.go` | `TestRecoveryCleansOrphans` | Unclassified |
| `internal/storage/store_test.go` | `TestSegmentRotationKeepsGlobalSequence` | Unclassified |
| `internal/storage/store_test.go` | `TestStorageLockIsExclusive` | Unclassified |
| `multidevice_test.go` | `TestConcurrentChangesConverge` | Traced in acceptance.md: MD-07, MD-08 |
| `multidevice_test.go` | `TestConcurrentChangesConvergeLiveInstances` | Traced in acceptance.md: MD-08 |
| `multidevice_test.go` | `TestConvergedStateNeverRacesWithIdentityReads` | Traced in acceptance.md: MD-12 |
| `multidevice_test.go` | `TestConvergedStateNeverWritesIdentity` | Traced in acceptance.md: MD-12 |
| `multidevice_test.go` | `TestDependentsWaitForMissingHistory` | Traced in acceptance.md: MD-16 |
| `multidevice_test.go` | `TestLiveInstancesTakeOtherDevicesChanges` | Traced in acceptance.md: MD-09 |
| `multidevice_test.go` | `TestLiveInstancesTakePersistedStateAfterRestart` | Traced in acceptance.md: MD-11 |
| `multidevice_test.go` | `TestOtherDevicesOccurrencesAreDelivered` | Traced in acceptance.md: MD-06 |
| `multidevice_test.go` | `TestOwnDeliveriesKeepLaterLocalChanges` | Traced in acceptance.md: MD-10 |
| `permission_test.go` | `TestStorageRefusingWritesRefusesChanges` | Traced in acceptance.md: WP-02 |
| `permission_test.go` | `TestWriteRefusedWhileRunningSwitchesToWriteNotPermitted` | Traced in acceptance.md: WP-03 |
| `process_test.go` | `TestHelperProcess` | Unclassified |
| `process_test.go` | `TestProcessConfigContract` | Unclassified |
| `process_test.go` | `TestProcessTerminationAndRecovery` | Unclassified |
| `runtime_test.go` | `TestBatchLimitSplitsCommits` | Unclassified |
| `runtime_test.go` | `TestChannelChangesTravelWithEvents` | Unclassified |
| `runtime_test.go` | `TestChannelErrorMessage` | Unclassified |
| `runtime_test.go` | `TestCommitFailureRollsBackBatch` | Unclassified |
| `runtime_test.go` | `TestConcurrentTransactions` | Unclassified |
| `runtime_test.go` | `TestConsumerClosedStreamIsDeliveryFailure` | Unclassified |
| `runtime_test.go` | `TestEveryTransactionIsAnOccurrence` | Unclassified |
| `runtime_test.go` | `TestFailureKeepsPrefixAndRejectsQueued` | Unclassified |
| `runtime_test.go` | `TestFailureOfFirstTransactionRejectsSequence` | Unclassified |
| `runtime_test.go` | `TestFloatValidation` | Unclassified |
| `runtime_test.go` | `TestInvalidTransactionsRollBack` | Unclassified |
| `runtime_test.go` | `TestPreparationRejectsInvalidArguments` | Unclassified |
| `runtime_test.go` | `TestQueuedTransactionsAreGroupCommitted` | Unclassified |
| `runtime_test.go` | `TestRejectionPausesUntilReceived` | Unclassified |
| `runtime_test.go` | `TestSchemaConflict` | Unclassified |
| `runtime_test.go` | `TestTransactionChangingSeveralEvents` | Unclassified |
