# Code notes: `drive`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## drive.go

### Package `drive`

Package drive is a client of the Google Drive API v3, written from Google's reference (developers.google.com/workspace/drive/api/reference/rest/v3): files.list, files.get with alt=media and Range, files.create and files.update with metadata, multipart, and media uploads, and the permissions calls. It knows nothing of eventlog's storage. Its base address is Google's unless given another, as tests give the emulator's.

### `DefaultBaseURL`

DefaultBaseURL is Google's address for the Drive API.

### `FolderMimeType`

FolderMimeType is the MIME type of a Drive folder.

### `MaxSimpleUpload`

MaxSimpleUpload is the largest content a multipart or media upload may carry; larger content needs a resumable upload.

### `const fileFields, permissionFields`

The fields the client asks for and reads; Drive returns only the fields a request names.

### `TokenSource`

TokenSource returns a valid access token for the signed-in account.

### `Client`

Client calls the Drive API as one signed-in account.

### `New`

New returns a client calling baseURL (DefaultBaseURL when empty) with h, authorized by token.

### `File`

File is a Drive file or folder's metadata.

### `User`

User is a file's owner.

### `Capabilities`

Capabilities is what the signed-in account may do with a file.

### `File.IsFolder`

IsFolder reports whether f is a folder.

### `fileResource`

fileResource is the JSON form of a files resource; Drive sends int64 values such as size as strings.

### `Error`

Error is an error response of the Drive API.

### `const ReasonNotFound, ReasonInsufficientFilePermissions, ReasonAuthError`

Error reasons the Drive API documents.

### `HasReason`

HasReason reports whether err is a Drive error with the given reason.

### `(*Client).do`

do sends a request with the access token and returns the response body, or the Drive error the response carries.

### `(*Client).List`

List returns every file matching a query in Drive's search syntax, in orderBy order (Drive's when empty), following pages to the end.

### `(*Client).Get`

Get returns a file's metadata; "root" names My Drive.

### `(*Client).Download`

Download returns length bytes of a file's content from offset, or all of it from offset when length is negative, with a partial download through a Range header.

### `newFile`

newFile is the metadata of a file or folder being created.

### `(*Client).CreateFolder`

CreateFolder creates a folder in parent, with appProperties.

### `ErrTooLarge`

ErrTooLarge reports content beyond MaxSimpleUpload.

### `(*Client).Create`

Create creates a file with content in parent, with one multipart upload: the JSON metadata part first, then the media part.

### `(*Client).UpdateContent`

UpdateContent replaces all of a file's content with one media upload.

### `Changes`

Changes are metadata changes of files.update; only what is set changes.

### In `Changes`

AppProperties sets each property, and removes one given as nil.

### `(*Client).Update`

Update changes a file's metadata: renaming, moving between folders, trashing or restoring, and its appProperties.

### `Permission`

Permission is one account's permission on a file.

### In `Permission`

Inherited reports that the permission comes from a folder above.

### `(*Client).Permissions`

Permissions lists every permission on a file, inherited ones included.

### `(*Client).Share`

Share gives a user a role ("reader" or "writer") on a file.

### `(*Client).OfferOwnership`

OfferOwnership offers ownership of a file to the account holding a permission, by setting pendingOwner on that permission.

### `(*Client).AcceptOwnership`

AcceptOwnership accepts an ownership offer of a file: the pending owner updates its own permission to role owner, acknowledging the transfer.

## drive_test.go

### `signedIn`

signedIn signs an account in through the emulator and returns a Drive client for it, pointed at the emulator.

### `steppingClock`

steppingClock returns a strictly later time on every reading, so files the emulator creates have distinct creation times however coarse the wall clock is; equal times would be ordered by random file ID, as on Drive.

### `TestFileCalls`

Files are created, read whole or in ranges, replaced, renamed, moved, and trashed, with their metadata decoded, sizes included.

### `TestTrashedFileRemainsReadableBySharedEditor`

A file moved to the owner's trash remains readable by another account that has access through the shared parent folder.

### `TestListFollowsPages`

List follows every page and keeps the requested order.

### `TestErrorsCarryTheReason`

Drive errors are decoded with their status and reason.

### `TestPermissionCalls`

The permission calls: sharing, an ownership offer, and its acceptance.
