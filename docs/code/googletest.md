# Code notes: `googletest`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## access.go

### `(*Emulator).roleOfLocked`

roleOfLocked returns an account's effective role on f, or "" when it has no access: owner, its own permission on f, or the role it holds on a folder above f, where owning that folder counts as writer.

### `(*Emulator).inheritedRoleLocked`

inheritedRoleLocked returns the role an account holds on f through the folders above it.

### `(*Emulator).capabilitiesLocked`

capabilitiesLocked reports what an account may do with f, as Drive's capabilities field does: only the owner may trash or delete.

### `(*file).setPermission`

setPermission gives account a direct role on f, replacing its earlier one.

### `(*Emulator).accountByPermissionIDLocked`

accountByPermissionIDLocked finds the account a permission ID belongs to.

## doc.go

### Package `googletest`

Package googletest is a test-only, in-process emulator of the Google services eventlog's web storage calls: OAuth sign-in and token refresh, and the Drive v3 file and permission calls, and Firebase Authentication and the Realtime Database that carry change notifications. Production code runs against it unchanged, with only its service addresses pointed at the emulator, so tests reach all of that code and never spend Google quota. No automated test, benchmark, or CI job calls real Google services.

The emulator serves Google's own paths on one local address:

```text
GET  /o/oauth2/v2/auth                 authorization (the browser step)
POST /token                            code exchange and token refresh
     /drive/v3/files...                file metadata, listing, ranged reads
     /upload/drive/v3/files...         file creation and content uploads
     /drive/v3/files/{id}/permissions  sharing and ownership offers
POST /v1/accounts:signInWithIdp        Google ID token for a Firebase one
POST /v1/token                         Firebase token refresh
     /rtdb/{path}.json                 Realtime Database REST and streams
```

Its behaviour follows what the feasibility checks observed of real Drive (docs/research/drive-access-model.md):

```text
  - The creating account owns a file. A file or folder an account has no
    access to is not found (404). Viewers are refused writes (403).
  - Sharing roles are inherited from the folders above a file; the owner of
    a folder holds an inherited writer role on files others create in it.
  - Creating a permission for an account that already has that access
    returns the existing permission unchanged. An ownership offer updates
    the new owner's permission with pendingOwner; the new owner accepts by
    updating it to role owner with transferOwnership. Afterwards the
    earlier owner is a writer: it can change the content but cannot trash
    the file (403 insufficientFilePermissions).
  - Folders are found by appProperties and '<owner>' in owners queries;
    owner email addresses compare without regard to case.
  - Content is read in byte ranges and always uploaded whole; there is no
    append. Trashed files stay readable by ID and are listed unless the
    query asks for trashed = false.
  - The app is in Testing: only listed test users may sign in, and a
    refresh token expires seven days after consent. Access tokens last an
    hour. Every Drive call needs the full drive scope.
```

Firebase follows its REST documentation:

```text
  - A sign-in with the openid scope returns a Google ID token, which
    signInWithIdp exchanges for a Firebase ID token and refresh token in
    the owner's project, recording the account there on its first
    exchange. ID tokens last an hour; Firebase refresh tokens do not
    expire.
  - The database answers GET, PUT, PATCH (children, with paths as keys),
    and DELETE of a location's JSON; it keeps no nulls or empty objects.
    Refusals are 401 with {"error": "..."}: an expired or unparseable
    token, or the security rules.
  - A GET with Accept: text/event-stream is redirected once (307), then
    streams: first a put of the whole value at "/", then a put for each
    changed value and a patch for each PATCH, with paths relative to the
    location, and keep-alive while idle.
  - The security rules of D-066 are enforced once the owner installs them;
    until then the database refuses everything, as in locked mode.
```

Some behaviour is modelled without an observation behind it, and is to be checked against real Drive when the manual runs of 12.8 and 12.9 happen: only a file's owner may trash it, whoever owns its folder; ownership moves only by the pending owner accepting an offer; readers cannot list permissions; and the default fields of each response. For Firebase: a stream whose sign-in expires sends auth_revoked and ends, and one whose read the rules no longer allow sends cancel with null data and ends; a connection beyond the free plan's 100, and any request while the database is switched off, gets 503; keep-alive comes every 30 seconds; and ID tokens are signed by the emulator's own key rather than Google's.

The emulator keeps its state on a real file system, in a folder it is given: each Drive file's content as a file named by its file ID, and all metadata, accounts, and tokens in a metadata file beside them, and the Realtime Database's data in a JSON file of its own, so large files are stored as they would be, an emulator restarted over the same folder keeps its contents, and a failing test leaves inspectable files. Its own code uses the Go standard library only, so the yardstick shares no code with what it measures. Its tests make every request a correct client makes through eventlog's service clients (internal/googleauth, internal/drive, internal/firebase), which are written from Google's contracts rather than the emulator's; where the two differ, the emulator is corrected (D-081). WriteClientFile and Browse give tests the client file and the browser step.

It counts requests and bytes per account and per call, a stream's bytes while it is open, so benchmarks can report Google calls, board writes, connections, and streamed bytes per operation, and it can add a delay to every call to model network latency.

## drive.go

### `fileMetadata`

fileMetadata is the writable metadata of a create or update request.

### `(*Emulator).resourceLocked`

resourceLocked renders f as a Drive files resource, as seen by account.

### `(*Emulator).lookupLocked`

lookupLocked finds a file the account can see, with "root" naming its My Drive. It writes a 404 and returns nil for anything the account has no access to, as Drive does.

### `(*Emulator).listFiles`

listFiles is files.list: the files the account can see that match q, in creation order or by orderBy, a page at a time.

### In `(*Emulator).listFiles`

Without pageSize a My Drive listing is whole; a larger size than the maximum is cut to it.

My Drive folders themselves are never listed.

### `(*Emulator).getFile`

getFile is files.get: a file's metadata, or with alt=media its content, in the byte range a Range header asks for.

### `parseRange`

parseRange parses a single "bytes=first-last" or "bytes=first-" range against a file of size bytes.

### `readUpload`

readUpload reads a request's metadata and content: JSON metadata alone, content alone with uploadType=media, or both with uploadType=multipart.

### `(*Emulator).createFile`

createFile is files.create: a folder or file owned by the caller, in a folder the caller can write to, or in its My Drive.

### `(*Emulator).updateFile`

updateFile is files.update: renaming, moving with addParents and removeParents, appProperties, trashing, and replacing the whole content. Changing a file needs the writer role; trashing or restoring it needs ownership.

### `applyAppProperties`

applyAppProperties sets each given property, removing one given as null.

## drive_test.go

### `TestCreatorOwnsFiles`

The creating account owns a file, with its size and parent.

### `TestUnsharedFolderIsNotFound`

A folder that is not shared with an account is not found, nor is anything in it, and listing it finds nothing.

### `TestViewerIsRefusedWrites`

A Viewer reads the folder's files but is refused every write.

### `TestRolesAreInheritedFromTheFolder`

Roles are inherited from the folder: an Editor changes the owner's files in it, and the folder's owner holds writer on files the Editor creates there.

### In `TestRolesAreInheritedFromTheFolder`

distinct creation times, so the listing order is fixed

### `TestRangedReads`

Reads take a byte range: a range past the end is cut to the end, and one starting past it is refused with 416; a folder has no content.

### `TestUploadsReplaceTheWholeContent`

Content is always uploaded whole: an upload replaces all of it.

### `TestRenameAndMove`

A file is renamed and moved with addParents and removeParents; writing parents directly, which no correct client does, is refused.

### `TestTrashedFilesStayReadableByID`

Trashed files stay readable by ID and are listed unless the query asks for trashed = false; only the owner may trash.

### `TestFolderFoundByTagAndOwner`

The folder is found by its tag and its owner, whose address compares without regard to case, the oldest first; others' folders with the same tag are not.

### `TestListingPagesAndRefusals`

A listing larger than the page size spans pages, which the client follows; an unsupported query is refused.

### In `TestListingPagesAndRefusals`

Distinct creation times: on a coarse wall clock, files created in one tick tie and are ordered by their random IDs, as on Drive.

### `TestLargeContentNeedsResumableUpload`

Content larger than a simple upload allows is refused by the client before it is sent.

## emulator.go

### `refreshTokenLife`

refreshTokenLife is how long a refresh token lasts in Testing status: seven days from consent.

### `idTokenLife`

idTokenLife is how long Google and Firebase ID tokens last.

### `defaultMaxConnections`

Free-plan and stream defaults of the Realtime Database.

### `Options`

Options configures an emulator.

### In `Options`

Now reads the emulator's clock; time.Now when nil. Tests set it to move time forward, as for token expiry.

Latency is added to every call before it is handled, to model network latency.

MaxConnections is how many Realtime Database connections may be open at once, streams and requests in progress together; 100, the free plan's limit, when zero.

KeepAlive is how often an idle stream sends keep-alive, and checks that its sign-in and read access still hold; 30 seconds when zero.

MaxPageSize is the most files one listing page holds, to which a larger pageSize is cut; Drive's 1000 when zero. Tests set it lower to make listings span pages.

### `Emulator`

Emulator is a running emulator of Google's OAuth and Drive services.

### In `Emulator`

signingIn is the account signing in at the browser for the next authorization request.

statsMu guards stats apart from mu, since responses, which are counted as they are written, are often written while mu is held.

database is the Realtime Database's data, kept in its own file.

streams are the open Realtime Database streams, and connections the open connections, streams and requests in progress together.

### `state`

state is everything the emulator keeps in its metadata file.

### In `state`

SigningKey signs the ID tokens the emulator issues.

### `firebaseProject`

firebaseProject is the owner's Firebase project.

### In `firebaseProject`

Refresh maps each Firebase refresh token to its account.

RulesOwner is the owner's address filled into the security rules once they are installed; before that every database request is refused, as in a new database's locked mode.

Off is set while the database is switched off, as when the free plan's monthly limits are exceeded.

### `account`

account is a Google account known to the emulator, keyed by its lowercased email address.

### In `account`

Subject is the account's Google ID, the sub of its ID tokens, and UID its Firebase user ID in the owner's project.

### `file`

file is one Drive file or folder's metadata.

### In `file`

Permissions are the file's own permissions, not those inherited from its folders; the owner's is implied by Owner.

### `permission`

permission is a direct permission of one account on a file.

### `CallStats`

CallStats counts the requests of one call by one account.

### `New`

New starts an emulator keeping its state in dir, continuing from the state already there.

### `(*Emulator).URL`

URL is the base address of every emulated service.

### `(*Emulator).Close`

Close stops the emulator at once, closing its connections. Every change is saved as it is made, so its state stays in its folder.

### `(*Emulator).Client`

Client returns the OAuth client registered with the emulator, as the client ID and secret of an OAuth client file.

### `(*Emulator).WriteClientFile`

WriteClientFile writes the emulator's OAuth client as the client file Google Cloud downloads for a Desktop app, with the emulator's sign-in and token addresses in place of Google's, which is all that differs.

### `(*Emulator).Browse`

Browse plays the person at the browser: it opens an authorization URL as the given account, consenting, and returns the query of the loopback redirect Google would send the browser to, holding the code or the error.

### `(*Emulator).AddTestUser`

AddTestUser adds a Google account listed as a test user of the app, which may sign in.

### `(*Emulator).AddAccount`

AddAccount adds a Google account that is not a test user of the app, which is refused at sign-in.

### `(*Emulator).SignIn`

SignIn sets the account that signs in at the browser for the following authorization requests, as a person choosing an account on Google's sign-in page.

### `(*Emulator).Share`

Share gives an account a role ("writer" or "reader") on a file or folder, as its owner does in Drive's sharing dialog.

### `(*Emulator).Stats`

Stats returns a copy of the call counts, per account and per call name, such as "drive.files.list". Calls made without a known account are counted under the empty account.

### `(*Emulator).ResetStats`

ResetStats clears the call counts.

### `(*Emulator).load`

load reads the metadata and database files, or starts a fresh state with a new OAuth client and Firebase project when there are none.

### `(*Emulator).saveLocked`

saveLocked writes the metadata file. A failure is a broken test setup, so it panics rather than letting the emulator drift from its folder.

### `writeAtomically`

writeAtomically replaces path with data through a temporary file. On Windows a replace is refused while another process, such as a virus scanner, has the file open, so a refused rename is retried for a moment.

### `newID`

newID returns a random identifier in the form of a Drive file ID.

### `call`

call is one request in progress: its name and account, filled in by the handler, for counting.

### `(*Emulator).routes`

routes counts and delays every call, then dispatches it.

### `(*Emulator).countRequest`

countRequest counts one request of a call. A stream counts its request when it opens, so open streams show as connections.

### `named`

named records the call's name for counting.

### `countingWriter`

countingWriter counts response bytes as they are written, so a stream's bytes are counted while it is open.

### `driveError`

driveError writes an error in the form of the Drive v3 API.

## fields.go

### `fieldSet`

fieldSet is a parsed fields parameter: the selected keys, each with the keys selected inside it, or nil to keep the whole value.

### `const defaultFileFields, defaultFileListFields, defaultPermissionFields, defaultPermissionList`

Default fields Drive returns when a request names none.

### `parseFields`

parseFields parses a fields parameter such as "nextPageToken,files(id,name,owners/emailAddress)"; "*" selects everything.

### `parseFieldList`

parseFieldList parses comma-separated fields up to a closing parenthesis or the end, returning what is left.

### `parseFieldPath`

parseFieldPath parses the rest of a slash path such as owners/emailAddress.

### `union`

union combines two selections of one key; selecting a key whole wins.

### `selectFields`

selectFields keeps only the selected parts of a JSON-shaped value.

## firebase.go

### `(*Emulator).Firebase`

Firebase returns the owner's Firebase project as the settings file names it: the database URL and the web API key.

### `idClaims`

idClaims are the claims of a Google or Firebase ID token.

### `(*Emulator).signLocked`

signLocked encodes claims as a JWT signed by the emulator. Real Google tokens are signed with RS256 by Google's keys; eventlog only passes them on, so the emulator signs with its own key, which only it checks.

### `(*Emulator).verifyLocked`

verifyLocked checks a token's signature and expiry and returns its claims.

### `(*Emulator).googleIDTokenLocked`

googleIDTokenLocked issues a Google ID token for an account, for the OAuth client, as a sign-in with the openid scope returns.

### `(*Emulator).firebaseIDTokenLocked`

firebaseIDTokenLocked issues a Firebase ID token for an account in the owner's project.

### `googleAPIError`

googleAPIError writes an error in the form of Google's Identity Toolkit and Secure Token APIs, with the error code as the message.

### `(*Emulator).checkAPIKey`

checkAPIKey refuses a request without the project's web API key.

### `(*Emulator).signInWithIdp`

signInWithIdp exchanges a Google ID token for a Firebase ID token and refresh token in the owner's project. The account is recorded in the project on its first exchange; nobody signs up.

### `(*Emulator).firebaseToken`

firebaseToken exchanges a Firebase refresh token for a new ID token. Firebase refresh tokens do not expire.

## firebase_test.go

### `TestGoogleIDTokenWithOpenIDScope`

A sign-in with the openid scope also returns a Google ID token naming the account, for the OAuth client; without it there is none.

### `TestFirebaseExchangesGoogleSignIn`

A Google ID token is exchanged for a Firebase session in the owner's project, which records the account on its first exchange with a stable user ID; a wrong API key, a tampered token, or an expired one is refused.

### `TestFirebaseTokenRefresh`

A Firebase ID token lasts an hour, after which the database refuses it; the refresh token, which does not expire, gets a new one. An unknown or missing refresh token is refused with its code, and a request with another grant type, which no correct client sends, too.

### `boardUsers`

boardUsers sets up the owner's database with the rules installed and a members list naming an editor as writer and a viewer as reader, and returns their sessions and a stranger's.

### `TestDatabaseIsLockedUntilRulesAreInstalled`

Until the owner installs the rules, the database refuses every request, as a new database's locked mode does.

### `TestSecurityRules`

The security rules. Only the owner writes the members list; each account reads its own entry; writers write the board only under their own user ID; members read the board; a non-member may only write its own membership request, which the owner reads; nothing is open to an unauthenticated request.

### `TestDatabaseWrites`

Writes: PATCH merges children and accepts paths as keys, DELETE removes, empty objects vanish; malformed JSON, which no correct client sends, is refused.

### `nextEvent`

nextEvent waits for a stream's next event.

### `expectEnded`

expectEnded checks the stream has ended.

### `TestStreamEvents`

A stream starts with the location's whole value, then carries a put for each changed value and a patch for each PATCH, with paths relative to the location; writes that change nothing, or elsewhere, send nothing; a write above the location sends its new value.

### `TestStreamIsRedirected`

A stream is redirected once to the server holding the data; the client follows it, so this is checked with a raw request that does not.

### `TestStreamKeepAlive`

An idle stream gets keep-alive, which the client skips; it shows in the streamed bytes.

### `TestStreamCancelledWhenAccessIsRemoved`

When the rules stop allowing a stream's read, as when the owner removes the account from the members list, the stream sends cancel and ends.

### `TestStreamAuthRevokedWhenTokenExpires`

When a stream's sign-in expires, it sends auth_revoked and ends.

### `TestDroppedStreamsReconnect`

A dropped connection ends the stream without an event; reconnecting starts again with the whole current value, changes made meanwhile included.

### `TestConnectionLimit`

The free plan allows 100 connections at once; beyond that a connection is refused until one closes.

### `TestDatabaseSwitchedOff`

When the database is switched off, as for exceeding the free plan, streams are dropped and requests refused until it is switched on.

### `TestDatabaseCallsAreCounted`

Board writes, connections, and streamed bytes are counted per account, a stream's bytes while it is still open.

### `TestDatabaseSurvivesRestart`

The database is kept on the real file system as a JSON file, with the rules and Firebase sign-ins in the metadata, so a restart keeps them.

## helpers_test.go

### Before `const owner, editor, viewer, stranger, loopback`

The emulator's tests make every request a correct client makes through eventlog's service clients, written from Google's contracts (D-081), and use raw HTTP only for requests no correct client sends.

### `testClock`

testClock is a clock a test moves forward by hand.

### `emulatedClient`

emulatedClient reads the emulator's client file, as a device reads the owner's.

### `signIn`

signIn runs the whole sign-in of an account for scopes and returns its tokens.

### `driveWith`

driveWith returns a Drive client pointed at the emulator using an access token.

### `driveAs`

driveAs signs an account in with the drive scope and returns its Drive client.

### `sharedFolder`

sharedFolder sets up an owner's tagged folder shared with an editor and a viewer, each signed in, and returns their Drive clients and the folder.

### `mustCreate`

mustCreate creates a file with content and returns its ID.

### `expectDriveError`

expectDriveError checks err is a Drive error with the status and reason.

### `tokenRequest`

tokenRequest posts a raw form to the token endpoint, for requests no correct client sends.

### `firebaseAs`

firebaseAs signs an account in to Google and Firebase and returns its Firebase Authentication client and session.

### `databaseOf`

databaseOf returns a client of the emulator's database.

### `expectDatabaseError`

expectDatabaseError checks err is a database error with the status.

### `claimsOf`

claimsOf decodes a token's claims without checking it.

## oauth.go

### `authCode`

authCode is an authorization code issued by the browser step, exchanged once for tokens.

### In `authCode`

Method is the PKCE method, plain or S256.

### `refreshToken`

refreshToken is a long-lived token, valid until seven days after consent while the app is in Testing.

### `(*Emulator).authorize`

authorize is the browser step: the account set with SignIn consents, and the browser is redirected to the loopback address with a code, or with access_denied for an account that is not a test user. A request Google would refuse outright gets an error page instead of a redirect.

### `(*Emulator).token`

token exchanges an authorization code, or refreshes an access token.

### In `(*Emulator).token`

The client secret is optional for installed apps, but checked when sent.

Refresh tokens are always returned for installed applications.

### `pkceChallenge`

pkceChallenge derives a PKCE challenge from a verifier by method.

### `(*Emulator).authorized`

authorized checks the bearer token of a Drive call and passes on the calling account: an unknown or expired token is refused with 401, and a token without the full drive scope with 403.

## oauth_test.go

### `TestSignInIssuesTokens`

The browser step redirects to the loopback address with a code and the state; the code is exchanged once for an access token and, as for every installed app, a refresh token; the access token makes Drive calls.

### `TestSignInRefusesAccountsNotListedAsTestUsers`

Only test users may sign in; any other account is sent back with access_denied.

### `TestCodeExchangeChecksTheRequest`

A code exchange is refused for a wrong client secret, another redirect address, or a wrong PKCE verifier; these are requests no correct client sends, so they are made raw.

### `TestAccessTokenExpiresAfterAnHour`

An access token lasts an hour, after which Drive refuses it with 401 authError and a refresh issues a new one.

### `TestRefreshTokenExpiresSevenDaysAfterConsent`

In Testing status a refresh token expires seven days after consent, and a new sign-in is needed.

### `TestDriveNeedsTheFullDriveScope`

Every Drive call needs the full drive scope; a token for drive.file alone is refused, as the feasibility check found, and an unknown token is not authenticated.

## permissions.go

### `permissionRequest`

permissionRequest is the body of a permissions create or update request.

### `(*Emulator).permissionResourceLocked`

permissionResourceLocked renders an account's effective permission on f.

### `(*Emulator).holdersLocked`

holdersLocked returns every account with access to f, the owner first and the rest by email address.

### `(*Emulator).listPermissions`

listPermissions is permissions.list: every account's effective permission, inherited ones included. It needs the writer role.

### `(*Emulator).createPermission`

createPermission is permissions.create for a user. Asking for access the account already has returns its existing permission unchanged, as Drive does for the owner's inherited permission.

### `(*Emulator).updatePermission`

updatePermission is permissions.update. The owner may change an account's role or offer it ownership with pendingOwner; the pending owner accepts by updating its own permission to role owner with transferOwnership=true, after which the earlier owner is a writer.

## permissions_test.go

### `permissionOf`

permissionOf finds an account's permission on a file.

### `TestOwnershipHandover`

The ownership check's steps, as observed on real Drive. The editor creates a file and owns it; sharing it with the owner returns the owner's inherited writer permission unchanged; updating that permission with pendingOwner offers ownership; the owner accepts with role owner and transferOwnership; afterwards the editor can change the content but cannot trash the file.

### `TestOwnershipTransferRefusals`

Ownership moves only when the pending owner accepts; nobody else can offer or take it, and a reader cannot list permissions.

### `TestOwnershipTransferNeedsAcknowledgement`

Accepting needs transferOwnership; a request without it, which no correct client sends, is refused.

### `TestSharingThroughTheAPI`

Sharing through the API gives an account access, also to the folder's files, whatever capitals its address is written with; sharing with an address that is no Google account is refused.

## query.go

### `predicate`

predicate reports whether a file matches a query, for the account asking.

### `parseQuery`

parseQuery parses the subset of Drive's query language eventlog uses: terms joined by "and", each one of

```text
name = 'x'                 mimeType = 'x'    mimeType != 'x'
'id' in parents            'email' in owners trashed = true|false
appProperties has { key='k' and value='v' }
```

Anything else is refused, as an unsupported query would be by Drive.

### `tokenize`

tokenize splits a query into words, operators, braces, and quoted values, where a backslash escapes a quote or backslash inside quotes.

## rtdb.go

### `databasePrefix`

databasePrefix is where the Realtime Database is served; the database URL the settings file names is the emulator's address followed by it.

### `streamBuffer`

streamBuffer is how many events a stream may fall behind before the emulator drops it, as a server drops a client that does not keep up.

### `stream`

stream is one open server-sent event stream of a database location.

### `streamEvent`

streamEvent is one event of a stream; a final event ends the stream.

### `(*Emulator).InstallRules`

InstallRules installs eventlog's published security rules with the owner's address filled in, as the owner pastes them into the Firebase console. Until then the database refuses every request, as a new database's locked mode does.

### `(*Emulator).SwitchOffDatabase`

SwitchOffDatabase switches the database off, as Firebase does when the free plan's monthly limits are exceeded: open streams are dropped and every request is refused until SwitchOnDatabase.

### `(*Emulator).SwitchOnDatabase`

SwitchOnDatabase switches the database on again, as at the start of a new month.

### `(*Emulator).DropStreams`

DropStreams drops every open stream without an event, as a lost network connection does.

### `(*Emulator).OpenStreams`

OpenStreams returns how many streams are open.

### `(*Emulator).Database`

Database returns the value stored at a database path such as "eventlog/<logID>/devices", or nil.

### `(*Emulator).databaseRequest`

databaseRequest serves the Realtime Database's REST interface: GET, PUT, PATCH, and DELETE of a location's JSON, and a GET with Accept: text/event-stream for a stream of its changes.

### In `(*Emulator).databaseRequest`

Streams are redirected to the server holding the data.

### `(*Emulator).writeLocked`

writeLocked applies writes, each a value for a path below path, saves the database, and sends each stream whose location changed its event.

### `(*Emulator).sendLocked`

sendLocked queues an event for a stream, dropping the stream when it has fallen too far behind.

### `(*Emulator).serveStream`

serveStream sends a stream's events: first a put of the location's whole value, then its changes, with keep-alive while idle. When the sign-in expires it sends auth_revoked, and when the rules stop allowing the read, cancel; either ends the stream.

### Before `emailKey`

The security rules (D-066), as published for the owner to install:

```text
/eventlog/{logID}/members              read, write: the owner
/eventlog/{logID}/members/{emailKey}   read: that account
/eventlog/{logID}/requests             read: the owner
/eventlog/{logID}/requests/{emailKey}  write: that account
/eventlog/{logID}/devices              read: the owner and members
/eventlog/{logID}/devices/{uid}        write: the owner or a writer
                                       member signed in as that uid
```

emailKey is the lowercased address with "." replaced by ",". As in Firebase, a grant at a location covers everything below it, and nothing is allowed that no rule grants.

### `(*Emulator).canReadLocked`

canReadLocked reports whether the rules let the signed-in account read path.

### `(*Emulator).canWriteLocked`

canWriteLocked reports whether the rules let the signed-in account write path.

### `(*Emulator).grantedLocked`

grantedLocked reports whether a rule grants access at path or above it.

### `(*Emulator).memberRoleLocked`

memberRoleLocked returns the account's role in a log's members list.

### `relative`

relative returns path below base as a stream event path such as "/a/b".

### `valueAt`

valueAt returns the value at path in a JSON tree, or nil.

### `setAt`

setAt returns a tree with value at path, copying only the objects along the path so earlier trees stay unchanged. A nil value removes the path, and objects left empty are removed, as the database keeps no empty objects.

### `normalize`

normalize removes nulls and empty objects from a written value.

## stats_test.go

### `TestCallsAreCountedPerAccountAndCall`

Calls are counted per account and per call, with the bytes of each request and response, so benchmarks can report Google calls and bytes.

### `TestLatencyIsAddedToEveryCall`

Every call is delayed by the configured latency.

### `TestRestartKeepsTheState`

The state is kept on a real file system: each file's content as a file named by its ID, and the metadata beside them, so an emulator restarted over the same folder keeps its files, accounts, and tokens.

## stdlib_test.go

### `TestEmulatorImportsOnlyTheStandardLibrary`

The emulator's own code uses only the Go standard library, so the yardstick shares no code with eventlog, which it measures; its tests use eventlog's service clients (D-081).
