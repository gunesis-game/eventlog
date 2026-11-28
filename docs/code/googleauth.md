# Code notes: `googleauth`

These notes hold what the code's comments used to say: each file's contracts, rationale, and the reasoning behind non-obvious steps. Code files carry no other comments, only a reference to their section here ([coding standard](../standards/coding.md#comments)). The design itself is owned by [architecture.md](../project/architecture.md); where the two differ, architecture.md wins and this file is corrected.

## googleauth.go

### Package `googleauth`

Package googleauth is a client of Google's OAuth 2.0 for installed (desktop) apps, written from Google's documentation of that flow (developers.google.com/identity/protocols/oauth2/native-app): an authorization URL with PKCE and state for a loopback redirect, the redirect's code or error, the code exchange, and token refresh. It knows nothing of eventlog's storage. The addresses come from the client file, so tests point it at the emulator by giving it the emulator's client file.

### `const defaultAuthURI, defaultTokenURI`

Google's documented endpoints, used when the client file names none.

### `const ScopeDrive, ScopeOpenID, ScopeEmail`

Scopes eventlog's web storage asks for: the full drive scope, and openid and email for the Google ID token Firebase exchanges.

### `Client`

Client is a Desktop-app OAuth client, as in the client file Google Cloud downloads.

### `ReadClientFile`

ReadClientFile reads a Desktop-app OAuth client file: its "installed" section's client_id and client_secret, and auth_uri and token_uri, which default to Google's endpoints.

### `Authorization`

Authorization is one sign-in in progress: the URL to open in a browser, and what checking its redirect and exchanging its code need.

### In `Authorization`

URL is the authorization request to open in a browser.

### `Client.Authorize`

Authorize starts a sign-in that returns to redirectURI, a loopback address such as http://127.0.0.1:8765, asking for scopes, with an S256 PKCE challenge and a random state. loginHint, when not empty, suggests the account to sign in with.

### `ErrAccessDenied`

ErrAccessDenied reports that the person at the browser declined, or that the account may not sign in, as an account not listed as a test user.

### `Authorization.Code`

Code returns the authorization code from the query of the loopback redirect, after checking its state.

### `Token`

Token is what the token endpoint returns.

### In `Token`

RefreshToken is set by a code exchange; a refresh keeps the earlier one.

IDToken is set when the openid scope was granted.

### `Error`

Error is an error response of the token endpoint.

### `ErrReapprovalNeeded`

ErrReapprovalNeeded reports a refresh token that no longer works, as when Google expires an app's authorization seven days after consent while it is in Testing status: the person must sign in again.

### `Client.Exchange`

Exchange exchanges an authorization's code for tokens.

### `Client.Refresh`

Refresh gets a new access token with a refresh token. A refresh token Google no longer accepts is reported as ErrReapprovalNeeded.

### `randomToken`

randomToken returns n random bytes, URL-safe base64 encoded: 48 bytes make a 64-character PKCE verifier, within its 43 to 128 characters.

## googleauth_test.go

### `emulated`

emulated starts the emulator and reads its client file, as a device reads the owner's.

### `signIn`

signIn runs the whole flow: the authorization URL, the browser step, the redirect's code, and the exchange.

### `TestReadClientFile`

A Desktop-app client file names the client and, in a full download, the endpoints; Google's are used when it names none.

### `TestAuthorizationURL`

The authorization URL carries the documented parameters, PKCE with S256, and a state.

### `TestSignInAndRefresh`

The whole sign-in against the emulator gives an access token, a refresh token, and a Google ID token; a refresh gives a new access token and keeps the refresh token.

### `TestSignInRefusals`

An account that is not a test user is refused at the browser; a redirect whose state differs is rejected.

### `TestReapprovalAfterSevenDays`

Seven days after consent, in Testing status, the refresh token stops working and the person must sign in again.
