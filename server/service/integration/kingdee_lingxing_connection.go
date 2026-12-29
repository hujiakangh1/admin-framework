package integration

import (
	"context"
	"errors"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/beisen"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/feishu"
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
	credentials, err := decryptCredentials(t.codec, config)
	if err != nil {
		return err
	}
	switch config.SystemType {
	case integrationModel.SystemTypeKingdee:
		return kingdee.NewHTTPClient(config, nil, credentials).TestConnection(ctx)
	case integrationModel.SystemTypeLingxing:
		return lingxing.NewHTTPClient(config, nil, credentials).TestConnection(ctx)
	case integrationModel.SystemTypeBeisen:
		return beisen.NewHTTPClient(config, nil, credentials).TestConnection(ctx)
	case integrationModel.SystemTypeFeishu:
		return feishu.NewHTTPClient(config, nil, credentials).TestConnection(ctx)
	default:
		return errors.New("configuration_error: unsupported systemType")
	}
}

// decryptCredentials never includes ciphertext or plaintext in its error.
func decryptCredentials(codec *SecretCodec, config integrationModel.KingdeeLingxingConfig) (transport.Credentials, error) {
	var credentials transport.Credentials
	for _, field := range []struct {
		encrypted string
		plain     *string
	}{
		{config.AppSecretEncrypted, &credentials.AppSecret},
		{config.UsernameEncrypted, &credentials.Username},
		{config.PasswordEncrypted, &credentials.Password},
	} {
		value, err := codec.Decrypt(field.encrypted)
		if err != nil {
			return transport.Credentials{}, errors.New("credential decryption failed; restore the matching deployment key or re-enter all saved credentials")
		}
		*field.plain = value
	}
	return credentials, nil
}
