# Code notes: `fieldschema`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## schema.go

### `Schema`

Schema is the resolved field selection of one concrete struct type: its reflected identity, the selected direct fields sorted bytewise by name, and the designated identity field.

### `Binding`

Binding binds one selected direct struct field.

### In `Binding`

Kind is the persisted primitive kind; reflect.Array for the identity.

### `(*Schema).Key`

Key returns the schema's concrete type key.

### `(*Schema).IdentityField`

IdentityField returns the designated identity field binding.

### `(*Schema).Descriptor`

Descriptor returns the information identity derivation uses.

### `(*Schema).SameShape`

SameShape reports whether two schemas select the same fields with the same roles and Go types.

### `(*Schema).FieldValue`

FieldValue returns a settable reflect.Value for a bound field, including unexported fields, on a pointer-to-struct instance.

### `Resolve`

Resolve validates a pointer-to-struct instance's selections and binds every selector to exactly one direct struct field.

## schema_test.go

### `TestResolveBindsDirectFieldsSortedByName`

Field selections bind direct fields of the Event, sorted by name, with one identity field.

### `TestResolveRejectsInvalidSelections`

Invalid field selections are rejected: no or two identities, duplicates, nested or foreign fields, and broken selectors.

### `TestResolveRejectsNonStructPointers`

Only a non-nil pointer to a struct resolves to a schema.

### `TestSchemaSameShape`

Schemas from the same selections have the same shape, and different selections do not.

## selection.go

### Package `fieldschema`

Package fieldschema resolves consumer field selections into schemas and captures, encodes, decodes, restores, and copies the selected field values.

### `Role`

Role says how a selected field is persisted.

### `Selection`

Selection is one selected direct struct field, before it is bound to a struct layout. The zero Selection is invalid.

### `Select`

Select builds a Selection from a typed selector returning a pointer to a field of T. P is the selector's result type (*V, **V, or *U).

## typekey.go

### `TypeKey`

TypeKey identifies a concrete Go type by reflected package path and name.

## value.go

### `Value`

Value is the strict type-tagged persisted form of one field value. Value holds a string for string, integer, float, and uuid tags, a bool for the bool tag, and nil for null.

### `Snapshot`

Snapshot is an immutable, ordered capture of a schema's selected fields.

### `Capture`

Capture reads and validates every selected field of instance. It also returns the raw identity value.

### `ValueFromRecord`

ValueFromRecord converts a decoded JSON field object into Value.

### `ValidatePersisted`

ValidatePersisted checks value-level rules the JSON Schema cannot express: exact integer ranges, finite floats, and canonical UUID text.

### `kindBits`

kindBits returns the persisted bit width for a kind. Go int and uint are always persisted as 64-bit values regardless of architecture.

### `parsePrimitive`

parsePrimitive parses a persisted numeric text value into int64, uint64, or float64 bits depending on kind, enforcing exact range and finiteness.

### `Decode`

Decode sets a bound field from its persisted value, preserving the field's concrete type, width, and nullability.

### `Restore`

Restore writes a captured snapshot back into instance's selected fields. It is used to roll back a rejected transaction.

### `CopySelected`

CopySelected returns a fresh instance holding isolated copies of instance's selected field values, whether or not they are valid.

## value_test.go

### `TestFieldValuesRoundTripPreservingTypesAndNullability`

Every supported type, width, named type, and nullability round-trips.

### `TestCaptureRejectsNonFiniteFloatsAndInvalidUTF8`

Non-finite floats and invalid UTF-8 are rejected when values are captured.

### `TestPersistedValueValidationEnforcesRanges`

Persisted values are validated against their type's range.

### `TestDecodeRejectsTypeAndNullabilityMismatch`

Decoding rejects a value whose type or nullability does not match the schema.

### `fieldOf`

Test helpers mirroring the root package's public selectors.
