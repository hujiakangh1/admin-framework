package lingxing

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// sign implements the Lingxing OpenAPI request signature: sorted key=value
// pairs (nil and empty strings dropped, objects as key-sorted compact JSON),
// upper-case MD5, AES-ECB with the AppID as key and PKCS#5 padding, Base64.
// The result is not URL-escaped; url.Values.Encode escapes it once.
func sign(params map[string]any, appID string) (string, error) {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	items := make([]string, 0, len(keys))
	for _, key := range keys {
		value, ok, err := canonicalValue(params[key])
		if err != nil {
			return "", err
		}
		if ok {
			items = append(items, key+"="+value)
		}
	}
	sum := md5.Sum([]byte(strings.Join(items, "&")))
	digest := []byte(strings.ToUpper(hex.EncodeToString(sum[:])))

	block, err := aes.NewCipher([]byte(appID))
	if err != nil {
		return "", errors.New("configuration_error: lingxing appKey must be 16, 24 or 32 characters to sign requests")
	}
	padding := aes.BlockSize - len(digest)%aes.BlockSize
	digest = append(digest, bytes.Repeat([]byte{byte(padding)}, padding)...)
	encrypted := make([]byte, len(digest))
	for start := 0; start < len(digest); start += aes.BlockSize {
		block.Encrypt(encrypted[start:start+aes.BlockSize], digest[start:start+aes.BlockSize])
	}
	return base64.StdEncoding.EncodeToString(encrypted), nil
}

func canonicalValue(value any) (string, bool, error) {
	switch v := value.(type) {
	case nil:
		return "", false, nil
	case string:
		return v, v != "", nil
	case bool:
		return strconv.FormatBool(v), true, nil
	case int:
		return strconv.Itoa(v), true, nil
	case int64:
		return strconv.FormatInt(v, 10), true, nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true, nil
	case json.Number:
		return v.String(), true, nil
	default:
		encoded, err := marshalCompact(v)
		if err != nil {
			return "", false, fmt.Errorf("configuration_error: could not encode lingxing request")
		}
		return encoded, true, nil
	}
}

// marshalCompact matches the signer's JSON: compact, map keys sorted (Go's
// default), no HTML escaping.
func marshalCompact(value any) (string, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
