# Code notes: `identity`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## identity.go

### `namespace`

namespace is the fixed UUID v5 namespace for eventlog identities.

### `EventDomain`

EventDomain and ChannelDomain prefix the canonical input so Event and Channel identities never collide.

### `MaxComponentBytes`

MaxComponentBytes bounds the package path, type name, and each field name.

### `MaxFieldCount`

MaxFieldCount bounds the exposed schema field count.

### `MaxCanonicalInputBytes`

MaxCanonicalInputBytes bounds the complete canonical identity input.

### `Descriptor`

Descriptor is the type and schema information that identity derives from. FieldNames must be sorted bytewise and include IdentityField.

### `CanonicalInput`

CanonicalInput builds the approved v1 canonical identity encoding: domain prefix, format byte, package path, type name, sorted schema field names, identity field name, and the UUID-tagged identity value.

### `Derive`

Derive returns the deterministic UUID v5 logical identity.

## identity_test.go

### `TestCanonicalInputLayout`

The canonical identity input matches the approved byte layout exactly.

### `TestDeriveRules`

Identity depends on type, schema, domain, and identity value only.

### `TestCanonicalInputLimits`

The canonical identity input refuses names and values beyond its limits.

### `TestNewRandom`

NewRandom returns distinct version 4, RFC 4122 variant UUIDs.

## uuid.go

### Package `identity`

Package identity defines eventlog's UUID representation and the canonical v1 identity encoding from which Event and Channel UUID v5 identities derive.

### `UUID`

UUID is the 16-byte identity value. Its canonical text form is lowercase, hyphenated 8-4-4-4-12 hex.

### `NewRandom`

NewRandom returns a random version 4 UUID, for identities generated once and then kept, such as a log's or a device's.

### `UUID.IsZero`

IsZero reports whether u is the all-zero UUID, which is never a valid identity.

### `ParseUUID`

ParseUUID accepts only the canonical lowercase hyphenated text form.

## uuid_test.go

### `TestUUIDTextRoundTrip`

A UUID's text form parses back to the same UUID, and malformed text is rejected.
