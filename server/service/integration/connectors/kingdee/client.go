package kingdee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	options, err := transport.ParseOptions("kingdee", c.config.ExtraConfigJSON)
	if err != nil {
		return err
	}
	if strings.TrimSpace(c.config.AccountID) == "" || strings.TrimSpace(c.credentials.Username) == "" {
		return errors.New("configuration_error: kingdee accountId and username are required")
	}
	mode := options.AuthMode
	if mode == "" {
		mode = "password"
		if c.config.AppKey != "" {
			mode = "app"
		}
	}
	payload := map[string]any{"acctID": c.config.AccountID, "username": c.credentials.Username, "lcid": options.LCID}
	endpoint := "Kingdee.BOS.WebApi.ServicesStub.AuthService."
	if mode == "app" {
		if strings.TrimSpace(c.config.AppKey) == "" || c.credentials.AppSecret == "" {
			return errors.New("configuration_error: kingdee appKey and appSecret are required for app authentication")
		}
		endpoint += "LoginByAppSecret.common.kdsvc"
		payload["appid"], payload["appsecret"] = c.config.AppKey, c.credentials.AppSecret
	} else {
		if c.credentials.Password == "" {
			return errors.New("configuration_error: kingdee password is required")
		}
		endpoint += "ValidateUser.common.kdsvc"
		payload["password"] = c.credentials.Password
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return errors.New("configuration_error: could not encode kingdee credentials")
	}
	data, err := transport.Post(ctx, c.httpClient, c.config.BaseURL, endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	var result struct{ LoginResultType *int }
	if json.Unmarshal(data, &result) != nil || result.LoginResultType == nil {
		return errors.New("invalid_response: kingdee did not return a login result")
	}
	if *result.LoginResultType != 1 {
		return fmt.Errorf("auth_failed: kingdee login rejected (result %d); check account, credentials and third-party authorization", *result.LoginResultType)
	}
	return nil
}

func (c *HTTPClient) ListEnabledOrdinaryWarehouses(ctx context.Context, updatedAfter *time.Time) ([]Warehouse, error) {
	return nil, fmt.Errorf("%w: kingdee warehouse list API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) ListSellableOrdinaryMaterials(ctx context.Context, updatedAfter *time.Time) ([]Material, error) {
	return nil, fmt.Errorf("%w: kingdee material list API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) FindSalesOrderByExternalNo(ctx context.Context, externalNo string) (*SalesOrderResult, error) {
	return nil, fmt.Errorf("%w: kingdee sales order lookup API is not implemented", transport.ErrNotImplemented)
}

func (c *HTTPClient) CreateSalesOrder(ctx context.Context, payload SalesOrderPayload) (SalesOrderResult, error) {
	return SalesOrderResult{}, fmt.Errorf("%w: kingdee sales order create API is not implemented", transport.ErrNotImplemented)
}
