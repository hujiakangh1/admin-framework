package integration

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSecretCodecEncryptDecrypt(t *testing.T) {
	codec, err := NewSecretCodec("12345678901234567890123456789012")
	require.NoError(t, err)

	cipherText, err := codec.Encrypt("plain-secret")
	require.NoError(t, err)
	require.NotEqual(t, "plain-secret", cipherText)
	require.True(t, strings.HasPrefix(cipherText, "v1:"))

	plainText, err := codec.Decrypt(cipherText)
	require.NoError(t, err)
	require.Equal(t, "plain-secret", plainText)
}

func TestSecretCodecRejectsInvalidKey(t *testing.T) {
	_, err := NewSecretCodec("short")
	require.Error(t, err)
}

func TestMaskSecret(t *testing.T) {
	require.Equal(t, "", MaskSecret(""))
	require.Equal(t, "****", MaskSecret("abc"))
	require.Equal(t, "ab****ij", MaskSecret("abcdefghij"))
}
