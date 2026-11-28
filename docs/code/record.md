# Code notes: `record`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## record.go

### Package `record`

Package record defines eventlog's v1 persisted records: their types, NDJSON framing, schema validation against the embedded canonical JSON Schemas, checksums, and transaction and stream validation.

### `Event`

Event is one Event occurrence. DeviceID names the device that wrote it; Vector is the Channel's version vector: for each device that has written to the Channel, how many of that device's occurrences of the Channel the writer had when it wrote this one, counting this one for the writer itself; HLC is the writer's hybrid logical clock reading (D-064).

### `(*Framer).Next`

next returns one newline-delimited record without its newline. A partial final line is reported as ErrIncompleteRecord and is not treated as a complete record.

### `Decode`

Decode validates a complete record and returns its concrete internal record type. The input excludes the framing newline.

## record_bench_test.go

### `BenchmarkEncodeEventRecord`

Encode and schema-validate one 1 KiB Event record. Smoke benchmark; no numeric targets are approved (D-040).

## record_test.go

### `testDevice`

testDevice is the writing device of test Event records.

### `TestEncodeDecodeRecord`

Records encode and decode without changing their meaning.

### `TestEncodeRecordRejectsSchemaInvalid`

A record that breaks its schema is not encoded.

### `TestDecodeRecordRejectsMalformedAndUnsupported`

Malformed records and unsupported format versions are rejected explicitly.

### `TestRecordFramer`

Consecutive framed records are split at their boundaries.

### `TestRecordFramerIncompleteTail`

An incomplete trailing frame is told apart from a complete record.

### `TestRecordFramerEmptyFrame`

An empty frame is rejected.

## schema.go

### `Validator`

Validator validates persisted JSON records against the canonical, embedded JSON Schema documents. It is internal so validation does not expand eventlog's consumer-facing API.

### In `NewValidator`

Register all schemas first, allowing relative references to resolve locally. No schema compilation or validation requires network access.

## schema_test.go

### `TestRecordSchemaValidator`

The embedded JSON Schemas accept valid records and reject invalid ones.

### `TestRecordSchemaValidatorRejectsUnknownKind`

A record of an unknown kind is rejected.

## stream.go

### `StreamValidation`

StreamValidation describes the verified prefix of a segment. IncompleteStart is set when the final transaction or frame is incomplete and identifies the byte offset at which recovery must truncate.

### `ValidateStream`

ValidateStream validates a segment whose first global sequence is expectedSequence. Segment sequences are global and therefore do not restart at 1.

## stream_test.go

### `TestValidateRecordStreamCommittedTransactions`

A stream of committed transactions validates in order.

### `TestValidateRecordStreamIdentifiesIncompleteTransactionStart`

Validation finds where an incomplete trailing transaction starts.

### In `TestValidateRecordStreamIdentifiesIncompleteTransactionStart`

A partial Commit frame leaves the preceding Channel+Event transaction uncommitted.

### `TestValidateRecordStreamRejectsSequenceGap`

A gap in the global sequence fails validation.

### `TestValidateRecordStreamRejectsCommitWithoutRecords`

A commit with no records fails validation.

### `TestValidateStreamRejectsZeroStart`

A stream cannot start at sequence zero.

## transaction.go

### `Checksum`

Checksum returns the lowercase SHA-256 checksum of the exact serialized transaction-record frames. Each frame must include its terminating newline. Commit records are not included.

### `ErrInvalidTransaction`

ErrInvalidTransaction marks a complete record group that violates the v1 transaction contract.

### `ValidateTransaction`

ValidateTransaction validates a complete transaction using decoded records and their exact newline-terminated serialized frames. A transaction belongs to one Channel and holds one or more Event records, each optionally preceded by a Channel record for that same Channel. The Commit record is decoded separately and is not included in frames.

## transaction_test.go

### `TestValidateTransactionChannelEvent`

A transaction with a new Channel and its Event validates.

### `TestValidateTransactionEventOnly`

A transaction with only an Event validates.

### `TestValidateTransactionRejectsContractViolations`

A transaction that breaks the record contract is rejected.

### `TestValidateTransactionMultipleOccurrences`

A transaction with several occurrences validates.

### `TestValidateTransactionRejectsMixedChannels`

A transaction mixing Channels is rejected.
