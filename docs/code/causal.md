# Code notes: `causal`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## hlc.go

### Package `causal`

Package causal holds the causal metadata eventlog records with each Event occurrence (D-064): hybrid logical clock timestamps.

### `Timestamp`

Timestamp is a hybrid logical clock reading: wall-clock milliseconds since the Unix epoch, and a logical counter that orders readings within the same millisecond or while the wall clock stands behind the last reading.

### `Timestamp.Compare`

Compare returns -1, 0, or 1 as t is before, equal to, or after u.

### `Clock`

Clock issues strictly increasing timestamps that follow the wall clock and never go backwards when it does. It is not safe for concurrent use.

### `NewClock`

NewClock returns a clock whose readings all come after last, reading the wall clock from now (time.Now when nil).

### `(*Clock).Observe`

Observe records a reading from another device, so every later reading of this clock comes after it: a reading that causally follows another is always the greater.

### `(*Clock).Tick`

Tick returns the next timestamp: the wall clock when it has moved past the last reading, otherwise the last reading with its counter advanced.

## hlc_test.go

### `manualTime`

manualTime is a wall clock a test sets by hand.

### `TestClockIsMonotonic`

Readings increase strictly, follow the wall clock forwards, and never go backwards when the wall clock is stepped back.

### `TestClockContinuesAfterLastReading`

A clock continues after the last reading it is given, even when the wall clock now stands behind it, as after a restart on a machine whose clock was set back.

### `TestClockCounterOverflow`

When the counter is exhausted the clock moves to the next millisecond.

### `TestClockObserve`

Observing another device's reading puts every later reading after it, and an earlier reading changes nothing.

### `TestCompare`

Readings order by wall time, then counter, so every device orders them the same way.
