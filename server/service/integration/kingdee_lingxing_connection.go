package integration

import (
	"context"
	"errors"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/lingxing"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

type savedConnectionTester struct{ codec *SecretCodec }

func (t *savedConnectionTester) TestConnection(ctx context.Context, config integrationModel.KingdeeLingxingConfig) error {
	if t.codec == nil {
		return errors.New("configuration_error: integration secret codec is required")
	}
	if err := transport.ValidateBaseURL(config.BaseURL); err != nil {
		return err
	}
	if _, err := transport.ParseOptions(config.SystemType, config.ExtraConfigJSON); err != nil {
		return err
	}
	var credentials transport.Credentials
	for _, field := range []struct {
		encrypted string
		plain     *string
	}{
		{config.AppSecretEncrypted, &credentials.AppSecret},
		{config.UsernameEncrypted, &credentials.Username},
		{config.PasswordEncrypted, &credentials.Password},
	} {
		value, err := t.codec.Decrypt(field.encrypted)
		if err != nil {
			return errors.New("credential decryption failed; restore the matching deployment key or re-enter all saved credentials")
		}
		*field.plain = value
	}
	switch config.SystemType {
	case integrationModel.SystemTypeKingdee:
		return kingdee.NewHTTPClient(config, nil, credentials).TestConnection(ctx)
	case integrationModel.SystemTypeLingxing:
		return lingxing.NewHTTPClient(config, nil, credentials).TestConnection(ctx)
	default:
		return errors.New("configuration_error: unsupported systemType")
	}
}
