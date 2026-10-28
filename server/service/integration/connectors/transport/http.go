package transport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Post never returns remote bodies or URL-bearing transport errors as error text.
func Post(ctx context.Context, client *http.Client, baseURL, endpoint, contentType string, body io.Reader) ([]byte, error) {
	if err := ValidateBaseURL(baseURL); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/"+endpoint, body)
	if err != nil {
		return nil, errors.New("configuration_error: invalid authentication request")
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	safeClient := http.Client{Timeout: 30 * time.Second}
	if client != nil {
		safeClient = *client
	}
	// Even 307/308 redirects can replay the credential-bearing body.
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := safeClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, errors.New("request_canceled: authentication check canceled")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("network_timeout: authentication check timed out")
		}
		return nil, errors.New("network_error: authentication request failed; check the address, network and TLS certificate")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("remote_error: authentication endpoint returned HTTP %d", response.StatusCode)
	}
	const maxResponseSize = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return nil, errors.New("network_error: authentication response could not be read")
	}
	if len(data) > maxResponseSize {
		return nil, errors.New("invalid_response: authentication response exceeds size limit")
	}
	return data, nil
}
