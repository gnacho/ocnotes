// Package webdav is a minimal WebDAV client for the backend's own storage
// layer: it talks to the user's OpenCloud space (PROPFIND/PUT/GET/DELETE/
// MKCOL/MOVE) using the same credential the client already sent to ocnotes,
// so note content and attachments can live as real files instead of rows in
// a database private to this app. It implements only what the Notes store
// needs, not a general-purpose WebDAV library.
package webdav

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Credential is the raw Authorization header value to forward to OpenCloud,
// exactly as the client sent it to ocnotes for this request (Basic user:app
// token, or Bearer session token). It is never cached past the request that
// carried it.
type Credential struct {
	Authorization string
}

// Resource is the subset of WebDAV properties the Notes store needs.
type Resource struct {
	// Path is relative to the client's base (the Notes folder root), using
	// "/" separators and no leading slash, e.g. "work/todo.md".
	Path         string
	IsCollection bool
	ETag         string
	Modified     time.Time
	FileID       string
	// Favorite reports the server's current oc:favorite value. It is read
	// here for completeness, but this backend does not rely on it being
	// writable: PROPPATCH on oc:favorite returns 403 on OpenCloud (verified
	// 2026-12-20 against drive.domatix.cloud), so favorite is tracked in the
	// store's own local index instead.
	Favorite bool
}

// ErrNotFound is returned when a GET/PROPFIND target does not exist.
type ErrNotFound struct{ Path string }

func (e *ErrNotFound) Error() string { return fmt.Sprintf("webdav: not found: %s", e.Path) }

// Client talks WebDAV against one base URL, e.g.
// "https://drive.domatix.cloud/dav/spaces/<driveID>".
type Client struct {
	base string
	http *http.Client
}

// NewClient builds a Client. httpClient may be nil to use http.DefaultClient.
func NewClient(base string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{base: strings.TrimRight(base, "/"), http: httpClient}
}

// encodePath percent-encodes each path segment without escaping the "/"
// separators, and without escaping an already-encoded path.
func encodePath(p string) string {
	p = strings.Trim(p, "/")
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (c *Client) url(path string) string {
	enc := encodePath(path)
	if enc == "" {
		return c.base + "/"
	}
	return c.base + "/" + enc
}

func (c *Client) newRequest(ctx context.Context, method, path string, cred Credential, body io.Reader, extraHeaders map[string]string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.url(path), body)
	if err != nil {
		return nil, err
	}
	if cred.Authorization != "" {
		req.Header.Set("Authorization", cred.Authorization)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	return req, nil
}

type xmlProp struct {
	GetETag         string `xml:"getetag"`
	GetLastModified string `xml:"getlastmodified"`
	FileID          string `xml:"fileid"`
	Favorite        string `xml:"favorite"`
	ResourceType    struct {
		Collection *struct{} `xml:"collection"`
	} `xml:"resourcetype"`
}

type xmlPropstat struct {
	Prop   xmlProp `xml:"prop"`
	Status string  `xml:"status"`
}

type xmlResponse struct {
	Href      string        `xml:"href"`
	Propstats []xmlPropstat `xml:"propstat"`
}

type xmlMultistatus struct {
	XMLName   xml.Name      `xml:"multistatus"`
	Responses []xmlResponse `xml:"response"`
}

const propfindBody = `<?xml version="1.0"?>
<d:propfind xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns">
  <d:prop>
    <d:getetag/><d:getlastmodified/><d:resourcetype/><oc:fileid/><oc:favorite/>
  </d:prop>
</d:propfind>`

func parseResource(href string, p xmlProp) Resource {
	r := Resource{
		ETag:         strings.Trim(p.GetETag, "\""),
		FileID:       p.FileID,
		IsCollection: p.ResourceType.Collection != nil,
		Favorite:     p.Favorite == "1",
	}
	if p.GetLastModified != "" {
		if t, err := time.Parse(http.TimeFormat, p.GetLastModified); err == nil {
			r.Modified = t
		}
	}
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	r.Path = href
	return r
}

// relativePath strips the client's own base path from an absolute href
// returned by the server, leaving a path relative to the WebDAV root this
// client was built with (which callers then strip further to the Notes
// folder they care about).
func (c *Client) relativePath(href string) string {
	baseURL, err := url.Parse(c.base)
	if err != nil {
		return strings.Trim(href, "/")
	}
	rel := strings.TrimPrefix(href, baseURL.Path)
	return strings.Trim(rel, "/")
}

// Propfind lists path at the given depth ("0" or "1"). path == "" means the
// client's own root. Collections appear with a trailing resource whose Path
// is the directory itself; callers filter that entry out when walking
// children (compare IsCollection and an empty-relative-to-itself path).
func (c *Client) Propfind(ctx context.Context, path, depth string, cred Credential) ([]Resource, error) {
	req, err := c.newRequest(ctx, "PROPFIND", path, cred, strings.NewReader(propfindBody), map[string]string{
		"Depth":        depth,
		"Content-Type": "application/xml",
	})
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, &ErrNotFound{Path: path}
	}
	if resp.StatusCode != http.StatusMultiStatus {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("webdav: PROPFIND %s: %d: %s", path, resp.StatusCode, string(data))
	}

	var ms xmlMultistatus
	if err := xml.NewDecoder(resp.Body).Decode(&ms); err != nil {
		return nil, fmt.Errorf("webdav: decode PROPFIND response: %w", err)
	}

	out := make([]Resource, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		var ok bool
		var prop xmlProp
		for _, ps := range r.Propstats {
			if strings.Contains(ps.Status, "200") {
				prop = ps.Prop
				ok = true
				break
			}
		}
		if !ok {
			continue
		}
		res := parseResource(r.Href, prop)
		res.Path = c.relativePath(res.Path)
		out = append(out, res)
	}
	return out, nil
}

// Stat is Propfind with Depth 0, returning the single resource at path.
func (c *Client) Stat(ctx context.Context, path string, cred Credential) (*Resource, error) {
	res, err := c.Propfind(ctx, path, "0", cred)
	if err != nil {
		return nil, err
	}
	if len(res) == 0 {
		return nil, &ErrNotFound{Path: path}
	}
	return &res[0], nil
}

// Get downloads path and returns its content plus the resource metadata
// (fetched with a separate PROPFIND, since GET alone does not reliably
// surface fileid/favorite across servers).
func (c *Client) Get(ctx context.Context, path string, cred Credential) ([]byte, *Resource, error) {
	req, err := c.newRequest(ctx, http.MethodGet, path, cred, nil, nil)
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil, &ErrNotFound{Path: path}
	}
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, nil, fmt.Errorf("webdav: GET %s: %d: %s", path, resp.StatusCode, string(data))
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}

	res, err := c.Stat(ctx, path, cred)
	if err != nil {
		return nil, nil, err
	}
	return data, res, nil
}

// Put uploads content to path (creating or replacing it) and returns the
// resource's fresh metadata.
func (c *Client) Put(ctx context.Context, path string, cred Credential, content []byte) (*Resource, error) {
	req, err := c.newRequest(ctx, http.MethodPut, path, cred, bytes.NewReader(content), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("webdav: PUT %s: %d: %s", path, resp.StatusCode, string(data))
	}

	return c.Stat(ctx, path, cred)
}

// Delete removes path. A missing path is not an error (idempotent delete),
// matching the behaviour the store already relies on for notes/attachments.
func (c *Client) Delete(ctx context.Context, path string, cred Credential) error {
	req, err := c.newRequest(ctx, http.MethodDelete, path, cred, nil, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("webdav: DELETE %s: %d: %s", path, resp.StatusCode, string(data))
	}
	return nil
}

// Mkcol creates the collection at path. An already-existing collection
// (405, the standard WebDAV response for MKCOL on an existing resource) is
// treated as success: callers call this to ensure a folder exists, not to
// assert it didn't.
func (c *Client) Mkcol(ctx context.Context, path string, cred Credential) error {
	req, err := c.newRequest(ctx, "MKCOL", path, cred, nil, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("webdav: MKCOL %s: %d: %s", path, resp.StatusCode, string(data))
}

// Move renames/moves a resource from one path to another within this
// client's base. overwrite controls the standard WebDAV Overwrite header.
func (c *Client) Move(ctx context.Context, from, to string, cred Credential, overwrite bool) error {
	destHeader := c.url(to)
	ow := "F"
	if overwrite {
		ow = "T"
	}
	req, err := c.newRequest(ctx, "MOVE", from, cred, nil, map[string]string{
		"Destination": destHeader,
		"Overwrite":   ow,
	})
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return &ErrNotFound{Path: from}
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("webdav: MOVE %s -> %s: %d: %s", from, to, resp.StatusCode, string(data))
}

// personalDrive is the subset of the Graph /me/drive response this backend
// needs: the WebDAV base URL for the user's own space.
type personalDrive struct {
	WebDavURL string `json:"-"`
	Root      struct {
		WebDavURL string `json:"webDavUrl"`
	} `json:"root"`
}

// DiscoverPersonalSpace resolves the WebDAV base URL for the authenticated
// user's own OpenCloud space, via Graph /me/drive, using the same
// credential forwarded to this backend's own auth. graphURL is the full
// "<scheme>://<host>/graph/v1.0/me/drive" endpoint.
func DiscoverPersonalSpace(ctx context.Context, graphURL string, cred Credential, httpClient *http.Client) (string, error) {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, graphURL, nil)
	if err != nil {
		return "", err
	}
	if cred.Authorization != "" {
		req.Header.Set("Authorization", cred.Authorization)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("graph /me/drive: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", fmt.Errorf("graph /me/drive: %d: %s", resp.StatusCode, string(data))
	}

	var drive personalDrive
	if err := json.NewDecoder(resp.Body).Decode(&drive); err != nil {
		return "", fmt.Errorf("graph /me/drive: decode: %w", err)
	}
	if drive.Root.WebDavURL == "" {
		return "", fmt.Errorf("graph /me/drive: empty webDavUrl")
	}
	return drive.Root.WebDavURL, nil
}
