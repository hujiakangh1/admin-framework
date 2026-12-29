package flows

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hub"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// The runner refuses a wrong list with a log line and then runs nothing.
func TestAllFlowsAreValid(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	hub.NewRunner(nil, All(), zap.New(core))
	require.Empty(t, logs.All())
}

// The names are stored with every task.
func TestFlowNames(t *testing.T) {
	var names []string
	for _, flow := range All() {
		names = append(names, flow.Name)
	}
	require.Equal(t, []string{"hr_department", "hr_position", "hr_employee", "feishu_expense", "feishu_payment", "feishu_contract"}, names)
}
