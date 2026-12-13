package xipdrive

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrNoAPIKey is what New answers when it is given no API key.
var ErrNoAPIKey = errors.New("xipdrive: no API key")

// ErrNotHTTPS is what New answers when the base URL is neither https nor on localhost.
var ErrNotHTTPS = errors.New("xipdrive: the base URL is not https")

// An Option sets what New takes beside your API key.
type Option func(*Configuration)

// WithBaseURL names where the API answers: https://api.xipdrive.com unless you name another. Your
// key is sent to that address alone, over https, or over http on localhost.
func WithBaseURL(baseURL string) Option {
	return func(cfg *Configuration) {
		cfg.Servers = ServerConfigurations{{URL: strings.TrimSuffix(baseURL, "/")}}
	}
}

// WithHTTPClient names the client each request is sent with: http.DefaultClient unless you give
// one. The SDK sends with a copy of it, which follows no redirect.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(cfg *Configuration) {
		cfg.HTTPClient = httpClient
	}
}

// New makes a client of XipDrive's API from your team's API key.
// Each request it sends to the API carries the key as a bearer token and names APIVersion in its
// Xip-Version header. The key isn't kept in the configuration, so that printing the client or what
// it holds shows none. A redirect is answered rather than followed: GetFileContent answers the 302
// whose Location header is the address the file's content is read from. A key that is empty or
// only spaces is refused with ErrNoAPIKey.
func New(apiKey string, options ...Option) (*APIClient, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, ErrNoAPIKey
	}
	cfg := NewConfiguration()
	cfg.AddDefaultHeader("Xip-Version", APIVersion)
	for _, option := range options {
		option(cfg)
	}
	base, err := url.Parse(cfg.Servers[0].URL)
	if err != nil {
		return nil, err
	}
	host := base.Hostname()
	local := host == "localhost" || net.ParseIP(host).IsLoopback()
	if base.Scheme != "https" && !(base.Scheme == "http" && local) {
		return nil, ErrNotHTTPS
	}
	cfg.HTTPClient = authorized(cfg.HTTPClient, base, apiKey)
	return NewAPIClient(cfg), nil
}

// authorized answers a copy of httpClient that sends the key with each request to base's scheme and
// host, and follows no redirect.
func authorized(httpClient *http.Client, base *url.URL, apiKey string) *http.Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	sending := *httpClient
	next := sending.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	sending.Transport = &bearer{
		scheme: base.Scheme,
		host:   base.Host,
		// A function, which fmt prints as an address, so that no print of the client shows the key.
		header: func() string { return "Bearer " + apiKey },
		next:   next,
	}
	sending.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &sending
}

// bearer is the http.RoundTripper that adds the key to a request for the API.
type bearer struct {
	scheme, host string
	header       func() string
	next         http.RoundTripper
}

// RoundTrip sends a copy of request with the key where it goes to the API, and request as it is
// where it goes anywhere else.
func (b *bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != b.scheme || request.URL.Host != b.host {
		return b.next.RoundTrip(request)
	}
	sent := request.Clone(request.Context())
	sent.Header.Set("Authorization", b.header())
	response, err := b.next.RoundTrip(sent)
	if response != nil {
		response.Request = request
	}
	// net/http parses a redirect's Location before it asks whether to follow it, and its error quotes
	// one it can't parse. That address opens a file, so such an answer is unreadable here.
	if response != nil && response.StatusCode >= 300 && response.StatusCode < 400 && response.StatusCode != http.StatusNotModified {
		location := response.Header.Get("Location")
		if _, unparsed := request.URL.Parse(location); location == "" || unparsed != nil {
			response.Body.Close()
			return nil, errUnreadable
		}
	}
	return response, err
}

// String prints a part of an upload with its address as *: the address is its own credential, which
// takes the part's bytes with no key, so no print of an answer shows it.
func (o UploadPartsInner) String() string {
	return fmt.Sprintf("{PartNumber:%d URL:* ExpiresAt:%s}", o.PartNumber, o.ExpiresAt.Format(time.RFC3339Nano))
}

// GoString prints a part as String does, for %#v.
func (o UploadPartsInner) GoString() string { return o.String() }
