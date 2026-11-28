// docs/code/googletest.md#emulatorgo

package googletest

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	metadataFileName      = "metadata.json"
	databaseFileName      = "rtdb.json"
	contentDirName        = "content"
	folderMimeType        = "application/vnd.google-apps.folder"
	driveScope            = "https://www.googleapis.com/auth/drive"
	accessTokenLife       = time.Hour
	refreshTokenLife      = 7 * 24 * time.Hour
	codeLife              = 10 * time.Minute
	idTokenLife           = time.Hour
	defaultMaxConnections = 100
	defaultKeepAlive      = 30 * time.Second
)

type Options struct {
	Now            func() time.Time
	Latency        time.Duration
	MaxConnections int
	KeepAlive      time.Duration
	MaxPageSize    int
}

type Emulator struct {
	dir      string
	options  Options
	listener net.Listener
	server   *http.Server

	mu          sync.Mutex
	state       *state
	signingIn   string
	statsMu     sync.Mutex
	stats       map[string]map[string]*CallStats
	database    any
	streams     map[*stream]struct{}
	connections int
}

type state struct {
	Client     oauthClient              `json:"client"`
	Accounts   map[string]*account      `json:"accounts"`
	Files      map[string]*file         `json:"files"`
	Codes      map[string]*authCode     `json:"codes"`
	Refresh    map[string]*refreshToken `json:"refresh_tokens"`
	Access     map[string]*accessToken  `json:"access_tokens"`
	SigningKey string                   `json:"signing_key"`
	Firebase   firebaseProject          `json:"firebase"`
}

type firebaseProject struct {
	ProjectID  string            `json:"project_id"`
	APIKey     string            `json:"api_key"`
	Refresh    map[string]string `json:"refresh_tokens"`
	RulesOwner string            `json:"rules_owner"`
	Off        bool              `json:"off"`
}

type oauthClient struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

type account struct {
	Email        string `json:"email"`
	TestUser     bool   `json:"test_user"`
	RootID       string `json:"root_id"`
	PermissionID string `json:"permission_id"`
	Subject      string `json:"subject"`
	UID          string `json:"uid"`
}

type file struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	MimeType      string            `json:"mime_type"`
	Parents       []string          `json:"parents"`
	Owner         string            `json:"owner"`
	AppProperties map[string]string `json:"app_properties"`
	Trashed       bool              `json:"trashed"`
	Size          int64             `json:"size"`
	CreatedTime   time.Time         `json:"created_time"`
	ModifiedTime  time.Time         `json:"modified_time"`
	Permissions   []*permission     `json:"permissions"`
}

type permission struct {
	Email        string `json:"email"`
	Role         string `json:"role"`
	PendingOwner bool   `json:"pending_owner"`
}

type CallStats struct {
	Requests      int
	RequestBytes  int64
	ResponseBytes int64
}

func New(dir string, options Options) (*Emulator, error) {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.MaxConnections == 0 {
		options.MaxConnections = defaultMaxConnections
	}
	if options.KeepAlive == 0 {
		options.KeepAlive = defaultKeepAlive
	}
	if options.MaxPageSize == 0 {
		options.MaxPageSize = maxPageSize
	}
	if err := os.MkdirAll(filepath.Join(dir, contentDirName), 0o755); err != nil {
		return nil, err
	}
	e := &Emulator{dir: dir, options: options, stats: make(map[string]map[string]*CallStats), streams: make(map[*stream]struct{})}
	if err := e.load(); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	e.listener = listener
	e.server = &http.Server{Handler: e.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		_ = e.server.Serve(listener)
	}()
	return e, nil
}

func (e *Emulator) URL() string {
	return "http://" + e.listener.Addr().String()
}

func (e *Emulator) Close() error {
	return e.server.Close()
}

func (e *Emulator) Client() (id, secret string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.state.Client.ID, e.state.Client.Secret
}

func (e *Emulator) WriteClientFile(path string) error {
	e.mu.Lock()
	client := map[string]any{"installed": map[string]any{
		"client_id":                   e.state.Client.ID,
		"project_id":                  e.state.Firebase.ProjectID,
		"auth_uri":                    e.URL() + "/o/oauth2/v2/auth",
		"token_uri":                   e.URL() + "/token",
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"client_secret":               e.state.Client.Secret,
		"redirect_uris":               []string{"http://localhost"},
	}}
	e.mu.Unlock()
	raw, err := json.MarshalIndent(client, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func (e *Emulator) Browse(authURL, email string) (url.Values, error) {
	e.SignIn(email)
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := browser.Get(authURL)
	if err != nil {
		return nil, err
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusFound {
		return nil, fmt.Errorf("authorization page answered %d", response.StatusCode)
	}
	location, err := url.Parse(response.Header.Get("Location"))
	if err != nil {
		return nil, err
	}
	return location.Query(), nil
}

func (e *Emulator) AddTestUser(email string) {
	e.addAccount(email, true)
}

func (e *Emulator) AddAccount(email string) {
	e.addAccount(email, false)
}

func (e *Emulator) addAccount(email string, testUser bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	key := strings.ToLower(email)
	if existing := e.state.Accounts[key]; existing != nil {
		existing.TestUser = testUser
		e.saveLocked()
		return
	}
	now := e.options.Now()
	root := &file{ID: newID(), Name: "My Drive", MimeType: folderMimeType, Owner: key, CreatedTime: now, ModifiedTime: now}
	e.state.Files[root.ID] = root
	e.state.Accounts[key] = &account{Email: email, TestUser: testUser, RootID: root.ID, PermissionID: newDigits(20), Subject: newDigits(21), UID: randomString(28, idAlphabet[:62])}
	e.saveLocked()
}

func (e *Emulator) SignIn(email string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.signingIn = strings.ToLower(email)
}

func (e *Emulator) Share(fileID, email, role string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	f := e.state.Files[fileID]
	if f == nil {
		return fmt.Errorf("no file %s", fileID)
	}
	key := strings.ToLower(email)
	if e.state.Accounts[key] == nil {
		return fmt.Errorf("no account %s", email)
	}
	f.setPermission(key, role)
	e.saveLocked()
	return nil
}

func (e *Emulator) Stats() map[string]map[string]CallStats {
	e.statsMu.Lock()
	defer e.statsMu.Unlock()
	out := make(map[string]map[string]CallStats, len(e.stats))
	for account, calls := range e.stats {
		out[account] = make(map[string]CallStats, len(calls))
		for call, s := range calls {
			out[account][call] = *s
		}
	}
	return out
}

func (e *Emulator) ResetStats() {
	e.statsMu.Lock()
	defer e.statsMu.Unlock()
	e.stats = make(map[string]map[string]*CallStats)
}

func (e *Emulator) load() error {
	raw, err := os.ReadFile(filepath.Join(e.dir, metadataFileName))
	if errors.Is(err, os.ErrNotExist) {
		e.state = &state{
			Client:     oauthClient{ID: newDigits(12) + "-" + newID() + ".apps.googleusercontent.com", Secret: "GOCSPX-" + newID()},
			Accounts:   make(map[string]*account),
			Files:      make(map[string]*file),
			Codes:      make(map[string]*authCode),
			Refresh:    make(map[string]*refreshToken),
			Access:     make(map[string]*accessToken),
			SigningKey: newID(),
			Firebase:   firebaseProject{ProjectID: "eventlog-" + strings.ToLower(randomString(6, idAlphabet[26:36])), APIKey: "AIza" + randomString(35, idAlphabet), Refresh: make(map[string]string)},
		}
		return e.writeState()
	}
	if err != nil {
		return err
	}
	var s state
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("emulator metadata: %w", err)
	}
	e.state = &s
	raw, err = os.ReadFile(filepath.Join(e.dir, databaseFileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &e.database); err != nil {
		return fmt.Errorf("emulator database: %w", err)
	}
	return nil
}

func (e *Emulator) saveLocked() {
	if err := e.writeState(); err != nil {
		panic(fmt.Sprintf("googletest: save metadata: %v", err))
	}
}

func (e *Emulator) writeState() error {
	raw, err := json.MarshalIndent(e.state, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomically(filepath.Join(e.dir, metadataFileName), raw)
}

func (e *Emulator) contentPath(id string) string {
	return filepath.Join(e.dir, contentDirName, id)
}

func writeAtomically(path string, data []byte) error {
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o644); err != nil {
		return err
	}
	var err error
	for attempt := 0; attempt < 100; attempt++ {
		if err = os.Rename(temporary, path); !errors.Is(err, fs.ErrPermission) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
	return err
}

const idAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func newID() string {
	return randomString(33, idAlphabet)
}

func newDigits(n int) string {
	return randomString(n, "0123456789")
}

func randomString(n int, alphabet string) string {
	raw := make([]byte, n)
	_, _ = rand.Read(raw)
	for i := range raw {
		raw[i] = alphabet[int(raw[i])%len(alphabet)]
	}
	return string(raw)
}

type call struct {
	name    string
	account string
	counted bool
}

type callKey struct{}

func (e *Emulator) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /o/oauth2/v2/auth", e.authorize)
	mux.HandleFunc("POST /token", e.token)
	mux.HandleFunc("GET /drive/v3/files", e.authorized(e.listFiles))
	mux.HandleFunc("POST /drive/v3/files", e.authorized(e.createFile))
	mux.HandleFunc("POST /upload/drive/v3/files", e.authorized(e.createFile))
	mux.HandleFunc("GET /drive/v3/files/{id}", e.authorized(e.getFile))
	mux.HandleFunc("PATCH /drive/v3/files/{id}", e.authorized(e.updateFile))
	mux.HandleFunc("PATCH /upload/drive/v3/files/{id}", e.authorized(e.updateFile))
	mux.HandleFunc("GET /drive/v3/files/{id}/permissions", e.authorized(e.listPermissions))
	mux.HandleFunc("POST /drive/v3/files/{id}/permissions", e.authorized(e.createPermission))
	mux.HandleFunc("PATCH /drive/v3/files/{id}/permissions/{permissionID}", e.authorized(e.updatePermission))
	mux.HandleFunc("POST /v1/accounts:signInWithIdp", e.signInWithIdp)
	mux.HandleFunc("POST /v1/token", e.firebaseToken)
	mux.HandleFunc(databasePrefix+"/", e.databaseRequest)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if e.options.Latency > 0 {
			time.Sleep(e.options.Latency)
		}
		c := &call{name: "unknown"}
		body := &countingReader{reader: r.Body}
		r.Body = body
		mux.ServeHTTP(&countingWriter{ResponseWriter: w, e: e, c: c}, r.WithContext(context.WithValue(r.Context(), callKey{}, c)))
		if !c.counted {
			e.countRequest(c, body.n)
		}
	})
}

func (e *Emulator) countRequest(c *call, requestBytes int64) {
	e.statsMu.Lock()
	defer e.statsMu.Unlock()
	c.counted = true
	s := e.statsLocked(c)
	s.Requests++
	s.RequestBytes += requestBytes
}

func (e *Emulator) statsLocked(c *call) *CallStats {
	calls := e.stats[c.account]
	if calls == nil {
		calls = make(map[string]*CallStats)
		e.stats[c.account] = calls
	}
	s := calls[c.name]
	if s == nil {
		s = &CallStats{}
		calls[c.name] = s
	}
	return s
}

func named(r *http.Request, name string) *call {
	c := r.Context().Value(callKey{}).(*call)
	c.name = name
	return c
}

type countingReader struct {
	reader io.ReadCloser
	n      int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.reader.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countingReader) Close() error {
	return c.reader.Close()
}

type countingWriter struct {
	http.ResponseWriter
	e *Emulator
	c *call
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.e.statsMu.Lock()
	w.e.statsLocked(w.c).ResponseBytes += int64(n)
	w.e.statsMu.Unlock()
	return n, err
}

func (w *countingWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	raw, _ := json.Marshal(value)
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	_, _ = w.Write(raw)
}

func driveError(w http.ResponseWriter, code int, reason, message string) {
	status := map[int]string{400: "INVALID_ARGUMENT", 401: "UNAUTHENTICATED", 403: "PERMISSION_DENIED", 404: "NOT_FOUND", 416: "OUT_OF_RANGE"}[code]
	detail := map[string]any{"message": message, "domain": "global", "reason": reason}
	if code == http.StatusUnauthorized {
		detail["location"], detail["locationType"] = "Authorization", "header"
	}
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": code, "message": message, "errors": []any{detail}, "status": status}})
}
