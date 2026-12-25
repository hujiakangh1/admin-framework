// Command kingdee-smoke checks the generic Kingdee document methods against a
// test account, using a connection saved in the admin UI. It only reads unless
// --write is given.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/core"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/initialize"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	"go.uber.org/zap"
	"gorm.io/gorm/logger"
)

const runTimeout = 10 * time.Minute

type options struct {
	config         string
	connection     uint
	queryForm      string
	queryKey       string
	queryFilter    string
	confirmAccount string
	audit          bool
	spec           *writeSpec // nil: read-only
}

// publicError marks an error whose text is safe to print.
type publicError struct{ error }

func run(args []string, output io.Writer, execute func(options) error) int {
	var o options
	var specPath string
	flags := flag.NewFlagSet("kingdee-smoke", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&o.config, "c", "", "configuration file (otherwise use existing bootstrap defaults)")
	flags.UintVar(&o.connection, "connection", 0, "saved Kingdee connection ID, 0 for the default connection")
	flags.StringVar(&o.queryForm, "query-form", "BD_MATERIAL", "form for the paging check")
	flags.StringVar(&o.queryKey, "query-key", "FMATERIALID", "internal ID field of that form")
	flags.StringVar(&o.queryFilter, "query-filter", "", "filter for the paging check")
	flags.StringVar(&specPath, "write", "", "JSON file describing the test document; creates one in Kingdee")
	flags.StringVar(&o.confirmAccount, "confirm-account", "", "account ID of the connection, required with --write")
	flags.BoolVar(&o.audit, "audit", false, "also submit, audit and unaudit the test document")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	switch {
	case flags.NArg() != 0:
		fmt.Fprintln(output, "不支持多余的参数。")
		return 2
	case o.audit && specPath == "":
		fmt.Fprintln(output, "--audit 必须和 --write 一起使用。")
		return 2
	case specPath != "" && o.confirmAccount == "":
		fmt.Fprintln(output, "--write 会在金蝶新增单据，必须用 --confirm-account 填写测试账套 ID。")
		return 2
	}
	if specPath != "" {
		spec, err := readWriteSpec(specPath)
		if err != nil {
			fmt.Fprintln(output, "写入文件无效：", err)
			return 2
		}
		o.spec = spec
	}
	if err := execute(o); err != nil {
		var public publicError
		switch {
		case errors.Is(err, errStepFailed):
			fmt.Fprintln(output, "联调未通过。")
		case errors.As(err, &public):
			fmt.Fprintln(output, "无法运行：", public.Error())
		default:
			fmt.Fprintln(output, "无法运行：请检查配置文件和数据库连接；为安全起见不显示详情。")
		}
		return 1
	}
	fmt.Fprintln(output, "联调通过。")
	return 0
}

func execute(o options) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = errors.New("bootstrap failed")
		}
	}()
	global.GVA_LOG = zap.NewNop()
	global.GVA_VP = core.ViperWithConfig(o.config)
	global.GVA_DB = initialize.Gorm()
	if global.GVA_DB == nil {
		return errors.New("database unavailable")
	}
	global.GVA_DB.Logger = logger.Default.LogMode(logger.Silent)
	sqlDB, err := global.GVA_DB.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	client, config, err := integration.NewKingdeeClient(global.GVA_DB, o.connection)
	if err != nil {
		return publicError{err}
	}
	second, _, err := integration.NewKingdeeClient(global.GVA_DB, o.connection)
	if err != nil {
		return publicError{err}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	return runSteps(ctx, os.Stdout, client, second, config.AccountID, o, time.Now())
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, execute)) }
