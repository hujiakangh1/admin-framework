package core

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/config"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestShortageModelComesFromTheEnvironment(t *testing.T) {
	old := global.GVA_CONFIG
	t.Cleanup(func() { global.GVA_CONFIG = old })
	global.GVA_CONFIG = config.Server{Shortage: config.Shortage{LLMBaseURL: "https://file.example.test", LLMModel: "from-file"}}
	applyEnvOverrides()
	require.Equal(t, "from-file", global.GVA_CONFIG.Shortage.LLMModel)

	t.Setenv("SHORTAGE_LLM_BASE_URL", "https://llm.example.test/v1")
	t.Setenv("SHORTAGE_LLM_MODEL", "demo-model")
	t.Setenv("SHORTAGE_LLM_API_KEY", "test-key-value")
	applyEnvOverrides()
	require.Equal(t, "https://llm.example.test/v1", global.GVA_CONFIG.Shortage.LLMBaseURL)
	require.Equal(t, "demo-model", global.GVA_CONFIG.Shortage.LLMModel)

	// The settings page shows and stores the configuration, so the key stays out.
	raw, err := yaml.Marshal(global.GVA_CONFIG)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "test-key-value")
}
