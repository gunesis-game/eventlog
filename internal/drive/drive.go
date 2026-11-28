// docs/code/drive.md#drivego

package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://www.googleapis.com"

const FolderMimeType = "application/vnd.google-apps.folder"

const MaxSimpleUpload = 5 << 20

const (
	fileFields       = "id,name,mimeType,parents,size,trashed,createdTime,modifiedTime,appProperties,owners(emailAddress,permissionId),capabilities(canModifyContent,canShare,canTrash,canDelete)"
	permissionFields = "id,type,emailAddress,role,pendingOwner,permissionDetails(inherited)"
)

type TokenSource func(ctx context.Context) (string, error)

type Client struct {
	http  *http.Client
	base  string
	token TokenSource
}

func New(h *http.Client, baseURL string, token TokenSource) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{http: h, base: strings.TrimSuffix(baseURL, "/"), token: token}
}

type File struct {
	ID            string
	Name          string
	MimeType      string
	Parents       []string
	Size          int64
	Trashed       bool
	CreatedTime   time.Time
	ModifiedTime  time.Time
	AppProperties map[string]string
	Owners        []User
	Capabilities  Capabilities
}

type User struct {
	EmailAddress string `json:"emailAddress"`
	PermissionID string `json:"permissionId"`
}

type Capabilities struct {
	CanModifyContent bool `json:"canModifyContent"`
	CanShare         bool `json:"canShare"`
	CanTrash         bool `json:"canTrash"`
	CanDelete        bool `json:"canDelete"`
}

func (f File) IsFolder() bool {
	return f.MimeType == FolderMimeType
}

type fileResource struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	MimeType      string            `json:"mimeType"`
	Parents       []string          `json:"parents"`
	Size          string            `json:"size"`
	Trashed       bool              `json:"trashed"`
	CreatedTime   time.Time         `json:"createdTime"`
	ModifiedTime  time.Time         `json:"modifiedTime"`
	AppProperties map[string]string `json:"appProperties"`
	Owners        []User            `json:"owners"`
	Capabilities  Capabilities      `json:"capabilities"`
}

func (r fileResource) file() (File, error) {
	f := File{ID: r.ID, Name: r.Name, MimeType: r.MimeType, Parents: r.Parents, Trashed: r.Trashed, CreatedTime: r.CreatedTime, ModifiedTime: r.ModifiedTime, AppProperties: r.AppProperties, Owners: r.Owners, Capabilities: r.Capabilities}
	if r.Size != "" {
		size, err := strconv.ParseInt(r.Size, 10, 64)
		if err != nil {
			return File{}, fmt.Errorf("drive: file %s size %q: %w", r.ID, r.Size, err)
		}
		f.Size = size
	}
	return f, nil
}

type Error struct {
	Status  int
	Reason  string
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("drive: %d %s: %s", e.Status, e.Reason, e.Message)
}

const (
	ReasonNotFound                    = "notFound"
	ReasonInsufficientFilePermissions = "insufficientFilePermissions"
	ReasonAuthError                   = "authError"
)

func HasReason(err error, reason string) bool {
	var driveErr *Error
	return errors.As(err, &driveErr) && driveErr.Reason == reason
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, contentType string, body []byte, header http.Header) ([]byte, http.Header, error) {
	token, err := c.token(ctx)
	if err != nil {
		return nil, nil, err
	}
	address := c.base + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return nil, nil, err
	}
	for key, values := range header {
		request.Header[key] = values
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, nil, err
	}
	if response.StatusCode >= 300 {
		return nil, nil, decodeError(response.StatusCode, raw)
	}
	return raw, response.Header, nil
}

func decodeError(status int, raw []byte) error {
	var body struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &body)
	e := &Error{Status: status, Message: body.Error.Message}
	if len(body.Error.Errors) > 0 {
		e.Reason = body.Error.Errors[0].Reason
	}
	return e
}

func (c *Client) fileCall(ctx context.Context, method, path string, query url.Values, contentType string, body []byte) (File, error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("fields", fileFields)
	raw, _, err := c.do(ctx, method, path, query, contentType, body, nil)
	if err != nil {
		return File{}, err
	}
	var resource fileResource
	if err := json.Unmarshal(raw, &resource); err != nil {
		return File{}, fmt.Errorf("drive: %w", err)
	}
	return resource.file()
}

func (c *Client) List(ctx context.Context, q, orderBy string) ([]File, error) {
	var files []File
	query := url.Values{"q": {q}, "fields": {"nextPageToken,files(" + fileFields + ")"}, "pageSize": {"1000"}}
	if orderBy != "" {
		query.Set("orderBy", orderBy)
	}
	for {
		raw, _, err := c.do(ctx, http.MethodGet, "/drive/v3/files", query, "", nil, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			NextPageToken string         `json:"nextPageToken"`
			Files         []fileResource `json:"files"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("drive: %w", err)
		}
		for _, resource := range page.Files {
			f, err := resource.file()
			if err != nil {
				return nil, err
			}
			files = append(files, f)
		}
		if page.NextPageToken == "" {
			return files, nil
		}
		query.Set("pageToken", page.NextPageToken)
	}
}

func (c *Client) Get(ctx context.Context, id string) (File, error) {
	return c.fileCall(ctx, http.MethodGet, "/drive/v3/files/"+url.PathEscape(id), nil, "", nil)
}

func (c *Client) Download(ctx context.Context, id string, offset, length int64) ([]byte, error) {
	header := http.Header{}
	switch {
	case length == 0:
		return []byte{}, nil
	case length > 0:
		header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+length-1))
	case offset > 0:
		header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	raw, _, err := c.do(ctx, http.MethodGet, "/drive/v3/files/"+url.PathEscape(id), url.Values{"alt": {"media"}}, "", nil, header)
	return raw, err
}

type newFile struct {
	Name          string            `json:"name"`
	MimeType      string            `json:"mimeType,omitempty"`
	Parents       []string          `json:"parents"`
	AppProperties map[string]string `json:"appProperties,omitempty"`
}

func (c *Client) CreateFolder(ctx context.Context, name, parent string, appProperties map[string]string) (File, error) {
	body, err := json.Marshal(newFile{Name: name, MimeType: FolderMimeType, Parents: []string{parent}, AppProperties: appProperties})
	if err != nil {
		return File{}, err
	}
	return c.fileCall(ctx, http.MethodPost, "/drive/v3/files", nil, "application/json; charset=UTF-8", body)
}

var ErrTooLarge = fmt.Errorf("drive: content over %d bytes needs a resumable upload", MaxSimpleUpload)

func (c *Client) Create(ctx context.Context, name, parent string, content []byte) (File, error) {
	if len(content) > MaxSimpleUpload {
		return File{}, ErrTooLarge
	}
	metadata, err := json.Marshal(newFile{Name: name, Parents: []string{parent}})
	if err != nil {
		return File{}, err
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err != nil {
		return File{}, err
	}
	_, _ = part.Write(metadata)
	if part, err = writer.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/octet-stream"}}); err != nil {
		return File{}, err
	}
	_, _ = part.Write(content)
	if err := writer.Close(); err != nil {
		return File{}, err
	}
	return c.fileCall(ctx, http.MethodPost, "/upload/drive/v3/files", url.Values{"uploadType": {"multipart"}}, "multipart/related; boundary="+writer.Boundary(), body.Bytes())
}

func (c *Client) UpdateContent(ctx context.Context, id string, content []byte) (File, error) {
	if len(content) > MaxSimpleUpload {
		return File{}, ErrTooLarge
	}
	return c.fileCall(ctx, http.MethodPatch, "/upload/drive/v3/files/"+url.PathEscape(id), url.Values{"uploadType": {"media"}}, "application/octet-stream", content)
}

type Changes struct {
	Name          *string
	Trashed       *bool
	AppProperties map[string]*string
	AddParents    []string
	RemoveParents []string
}

func (c *Client) Update(ctx context.Context, id string, changes Changes) (File, error) {
	patch := map[string]any{}
	if changes.Name != nil {
		patch["name"] = *changes.Name
	}
	if changes.Trashed != nil {
		patch["trashed"] = *changes.Trashed
	}
	if changes.AppProperties != nil {
		patch["appProperties"] = changes.AppProperties
	}
	body, err := json.Marshal(patch)
	if err != nil {
		return File{}, err
	}
	query := url.Values{}
	if len(changes.AddParents) > 0 {
		query.Set("addParents", strings.Join(changes.AddParents, ","))
	}
	if len(changes.RemoveParents) > 0 {
		query.Set("removeParents", strings.Join(changes.RemoveParents, ","))
	}
	return c.fileCall(ctx, http.MethodPatch, "/drive/v3/files/"+url.PathEscape(id), query, "application/json; charset=UTF-8", body)
}

type Permission struct {
	ID           string
	Type         string
	EmailAddress string
	Role         string
	PendingOwner bool
	Inherited    bool
}

type permissionResource struct {
	ID                string `json:"id"`
	Type              string `json:"type"`
	EmailAddress      string `json:"emailAddress"`
	Role              string `json:"role"`
	PendingOwner      bool   `json:"pendingOwner"`
	PermissionDetails []struct {
		Inherited bool `json:"inherited"`
	} `json:"permissionDetails"`
}

func (r permissionResource) permission() Permission {
	p := Permission{ID: r.ID, Type: r.Type, EmailAddress: r.EmailAddress, Role: r.Role, PendingOwner: r.PendingOwner}
	for _, detail := range r.PermissionDetails {
		p.Inherited = p.Inherited || detail.Inherited
	}
	return p
}

func (c *Client) permissionCall(ctx context.Context, method, path string, query url.Values, body any) (Permission, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return Permission{}, err
	}
	if query == nil {
		query = url.Values{}
	}
	query.Set("fields", permissionFields)
	response, _, err := c.do(ctx, method, path, query, "application/json; charset=UTF-8", raw, nil)
	if err != nil {
		return Permission{}, err
	}
	var resource permissionResource
	if err := json.Unmarshal(response, &resource); err != nil {
		return Permission{}, fmt.Errorf("drive: %w", err)
	}
	return resource.permission(), nil
}

func (c *Client) Permissions(ctx context.Context, id string) ([]Permission, error) {
	query := url.Values{"fields": {"nextPageToken,permissions(" + permissionFields + ")"}}
	var permissions []Permission
	for {
		raw, _, err := c.do(ctx, http.MethodGet, "/drive/v3/files/"+url.PathEscape(id)+"/permissions", query, "", nil, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			NextPageToken string               `json:"nextPageToken"`
			Permissions   []permissionResource `json:"permissions"`
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, fmt.Errorf("drive: %w", err)
		}
		for _, resource := range page.Permissions {
			permissions = append(permissions, resource.permission())
		}
		if page.NextPageToken == "" {
			return permissions, nil
		}
		query.Set("pageToken", page.NextPageToken)
	}
}

func (c *Client) Share(ctx context.Context, id, email, role string) (Permission, error) {
	return c.permissionCall(ctx, http.MethodPost, "/drive/v3/files/"+url.PathEscape(id)+"/permissions", nil, map[string]string{"type": "user", "role": role, "emailAddress": email})
}

func (c *Client) OfferOwnership(ctx context.Context, id, permissionID string) (Permission, error) {
	return c.permissionCall(ctx, http.MethodPatch, "/drive/v3/files/"+url.PathEscape(id)+"/permissions/"+url.PathEscape(permissionID), nil, map[string]bool{"pendingOwner": true})
}

func (c *Client) AcceptOwnership(ctx context.Context, id, permissionID string) (Permission, error) {
	return c.permissionCall(ctx, http.MethodPatch, "/drive/v3/files/"+url.PathEscape(id)+"/permissions/"+url.PathEscape(permissionID), url.Values{"transferOwnership": {"true"}}, map[string]string{"role": "owner"})
}
