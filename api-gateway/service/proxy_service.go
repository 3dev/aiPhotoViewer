package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/3dev/api-gateway/model"
	"github.com/go-resty/resty/v2"
)

// ProxyService forwards requests to downstream microservices using Resty v2.
type ProxyService struct {
	authURL      string
	photoURL     string
	searchURL    string
	client       *resty.Client
	uploadClient *resty.Client
	streamClient *resty.Client
}

// NewProxyService constructs a ProxyService with dedicated clients for standard, upload, and SSE/streaming calls.
func NewProxyService(authURL, photoURL, searchURL string, requestTimeout, uploadTimeout time.Duration) *ProxyService {
	return &ProxyService{
		authURL:      strings.TrimRight(authURL, "/"),
		photoURL:     strings.TrimRight(photoURL, "/"),
		searchURL:    strings.TrimRight(searchURL, "/"),
		client:       resty.New().SetTimeout(requestTimeout),
		uploadClient: resty.New().SetTimeout(uploadTimeout),
		streamClient: resty.New().SetTimeout(0),
	}
}

// UpstreamResponse wraps the raw streaming response returned by Resty.
type UpstreamResponse struct {
	StatusCode int
	Headers    http.Header
	Body       io.ReadCloser
}

// ForwardAuth proxies a request to auth-service.
func (p *ProxyService) ForwardAuth(ctx context.Context, method, pathWithQuery string, body io.Reader, headers http.Header, identity *model.Identity) (*UpstreamResponse, error) {
	return p.forward(ctx, p.client, p.authURL+pathWithQuery, method, body, headers, identity)
}

// ForwardPhoto proxies a request to photo-service.
func (p *ProxyService) ForwardPhoto(ctx context.Context, method, pathWithQuery string, body io.Reader, headers http.Header, identity *model.Identity, isUpload, isStream bool) (*UpstreamResponse, error) {
	cl := p.client
	if isStream {
		cl = p.streamClient
	} else if isUpload {
		cl = p.uploadClient
	}
	return p.forward(ctx, cl, p.photoURL+pathWithQuery, method, body, headers, identity)
}

// ForwardSearch proxies a request to search-service.
func (p *ProxyService) ForwardSearch(ctx context.Context, method, pathWithQuery string, body io.Reader, headers http.Header, identity *model.Identity) (*UpstreamResponse, error) {
	return p.forward(ctx, p.client, p.searchURL+pathWithQuery, method, body, headers, identity)
}

func (p *ProxyService) forward(
	ctx context.Context,
	client *resty.Client,
	targetURL string,
	method string,
	body io.Reader,
	inHeaders http.Header,
	identity *model.Identity,
) (*UpstreamResponse, error) {
	req := client.R().
		SetContext(ctx).
		SetDoNotParseResponse(true)

	if ct := inHeaders.Get("Content-Type"); ct != "" {
		req.SetHeader("Content-Type", ct)
	}
	if accept := inHeaders.Get("Accept"); accept != "" {
		req.SetHeader("Accept", accept)
	}
	if cookie := inHeaders.Get("Cookie"); cookie != "" {
		req.SetHeader("Cookie", cookie)
	}

	// Never trust caller-supplied identity headers; only attach verified identity.
	if identity != nil {
		req.SetHeader("X-User-ID", identity.UserID)
		req.SetHeader("X-User-Email", identity.Email)
		req.SetHeader("X-User-Name", identity.Username)
	}

	if body != nil {
		req.SetBody(body)
	}

	resp, err := req.Execute(method, targetURL)
	if err != nil {
		return nil, fmt.Errorf("upstream %s %s failed: %w", method, targetURL, err)
	}
	return &UpstreamResponse{
		StatusCode: resp.StatusCode(),
		Headers:    resp.Header(),
		Body:       resp.RawBody(),
	}, nil
}
