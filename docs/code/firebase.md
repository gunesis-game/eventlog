# Code notes: `firebase`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## firebase.go

### Package `firebase`

Package firebase is a client of Firebase Authentication and the Firebase Realtime Database REST API, written from Firebase's reference (firebase.google.com/docs/reference/rest/auth and firebase.google.com/docs/reference/rest/database): exchanging a Google ID token for a Firebase one and refreshing it, reading and writing database locations, and streaming their changes as server-sent events. It knows nothing of eventlog's storage. Its addresses are Firebase's unless given others, as tests give the emulator's.

### `const DefaultIdentityToolkitURL, DefaultSecureTokenURL`

Firebase's documented addresses for Authentication.

### `Auth`

Auth calls Firebase Authentication for one project, identified by its web API key.

### `NewAuth`

NewAuth returns an Authentication client for the project of apiKey, calling identityURL and tokenURL, Firebase's when empty.

### `Session`

Session is a Firebase sign-in: the user's ID in the project, an ID token for database requests, and the refresh token that renews it.

### `AuthError`

AuthError is an error response of Firebase Authentication, whose message starts with an error code such as INVALID_REFRESH_TOKEN.

### `(*AuthError).Code`

Code returns the error code the message starts with.

### `(*Auth).SignInWithGoogle`

SignInWithGoogle exchanges a Google ID token for a Firebase session with accounts:signInWithIdp. The account is recorded in the project on its first sign-in.

### `(*Auth).Refresh`

Refresh exchanges a session's refresh token for a new ID token.

### `Database`

Database calls one Realtime Database through its REST API.

### `NewDatabase`

NewDatabase returns a client of the database at databaseURL, as the Firebase console shows it, such as https://<name>.firebaseio.com.

### `DatabaseError`

DatabaseError is an error response of the database, such as 401 "Permission denied" when the security rules refuse a request.

### `(*DatabaseError).Unavailable`

Unavailable reports the database answering 503, temporarily unavailable.

### `(*Database).address`

address returns the REST address of a location: its path with .json, authorized by idToken when not empty.

### `(*Database).Get`

Get reads a location into out; a location with no data reads as JSON null.

### `(*Database).Put`

Put replaces a location's data with value.

### `(*Database).Patch`

Patch replaces the named children of a location, leaving the others; a key may be a path below the location.

### `(*Database).Delete`

Delete removes a location's data.

### `Event`

Event is one change of a streamed location. For put, the data at Path, relative to the streamed location, is replaced by Data; for patch, each key of Data replaces that child at Path. Cancel and AuthRevoked end the stream: the rules no longer allow the read, or the ID token has expired.

### `const Put, Patch, Cancel, AuthRevoked`

Event types of a stream.

### `Stream`

Stream is an open stream of a location's changes.

### `(*Database).Stream`

Stream opens a stream of a location: an HTTP GET with Accept: text/event-stream, following the redirect to the server holding the data. Its first event is a put of the location's whole data at "/".

### `(*Stream).Next`

Next returns the stream's next event, skipping keep-alive. After cancel or auth_revoked, and when the connection ends, it returns io.EOF.

### `(*Stream).readEvent`

readEvent reads one server-sent event: its event line and data lines, up to the blank line that ends it.

### `(*Stream).Close`

Close closes the stream's connection.

## firebase_test.go

### `signIn`

signIn signs an account in to Google with the openid scope and exchanges its ID token for a Firebase session, all through the emulator.

### `TestSessions`

A Google sign-in becomes a Firebase session, which a refresh renews; an unknown refresh token is refused with its error code.

### `TestReadsAndWrites`

Locations are written, merged, read, and deleted; the rules' refusal is a 401 database error.

### `TestStream`

A stream starts with the whole data, then carries puts and patches with paths relative to the location; it ends with cancel when the rules stop allowing the read.

### `TestStreamAuthRevoked`

When the ID token expires, an open stream gets auth_revoked and ends.

### `TestUnavailable`

A switched-off database answers 503, reported as unavailable.
