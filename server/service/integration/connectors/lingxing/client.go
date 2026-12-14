package lingxing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

type HTTPClient struct {
	config      integrationModel.KingdeeLingxingConfig
	httpClient  *http.Client
	credentials transport.Credentials
}

func NewHTTPClient(config integrationModel.KingdeeLingxingConfig, httpClient *http.Client, credentials ...transport.Credentials) *HTTPClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	client := &HTTPClient{config: config, httpClient: httpClient}
	if len(credentials) > 0 {
		client.credentials = credentials[0]
	}
	return client
}

func (c *HTTPClient) TestConnection(ctx context.Context) error {
	if strings.TrimSpace(c.config.AppKey) == "" || c.credentials.AppSecret == "" {
		return errors.New("configuration_error: lingxing appKey and appSecret are required")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("appId", c.config.AppKey); err != nil {
		return errors.New("configuration_error: could not encode lingxing credentials")
	}
	if err := writer.WriteField("appSecret", c.credentials.AppSecret); err != nil {
		return errors.New("configuration_error: could not encode lingxing credentials")
	}
	if err := writer.Close(); err != nil {
		return errors.New("configuration_error: could not encode lingxing credentials")
	}
	data, err := transport.Post(ctx, c.httpClient, c.config.BaseURL, "api/auth-server/oauth/access-token", writer.FormDataContentType(), &body)
	if err != nil {
		return err
	}
	var result struct {
		Code json.Number `json:"code"`
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &result) != nil {
		return errors.New("invalid_response: lingxing did not return a valid token response")
	}
	code, err := result.Code.Int64()
	if err != nil {
		return errors.New("invalid_response: lingxing did not return a status code")
	}
	if code != 200 {
		return fmt.Errorf("auth_failed: lingxing token request rejected (code %d); check app credentials and IP allowlist", code)
	}
	if strings.TrimSpace(result.Data.AccessToken) == "" {
		return errors.New("invalid_response: lingxing returned an empty access token")
	}
	return nil
}

func (c *HTTPClient) ListShippedOrCompletedSalesOrders(ctx context.Context, updatedAfter *time.Time, startTime *time.Time, endTime *time.Time) ([]SalesOrder, error) {
	return nil, fmt.Errorf("%w: lingxing sales order list API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) UpsertWarehouse(ctx context.Context, warehouse WarehousePayload) (WarehouseResult, error) {
	return WarehouseResult{}, fmt.Errorf("%w: lingxing warehouse upsert API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) UpsertProductSKU(ctx context.Context, product ProductSKUPayload) (ProductSKUResult, error) {
	return ProductSKUResult{}, fmt.Errorf("%w: lingxing product SKU upsert API is not implemented", transport.ErrNotImplemented)
}
