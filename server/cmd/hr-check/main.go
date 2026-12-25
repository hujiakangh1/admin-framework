// Command hr-check checks the Beisen connection saved in the admin UI before
// the HR sync is switched on. It never writes to Beisen or Kingdee.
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

const runTimeout = 30 * time.Minute

type options struct {
	config string
	beisen uint
	probe  bool
	user   int64
}

// publicError marks an error whose text is safe to print.
type publicError struct{ error }

// errStepFailed means the failure has already been printed.
var errStepFailed = errors.New("check failed")

func run(args []string, output io.Writer, execute func(options) error) int {
	var o options
	flags := flag.NewFlagSet("hr-check", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&o.config, "c", "", "configuration file (otherwise use existing bootstrap defaults)")
	flags.UintVar(&o.beisen, "beisen", 0, "saved Beisen connection ID, 0 for the default connection")
	flags.BoolVar(&o.probe, "probe", false, "check how the Beisen endpoints really behave; prints counts and codes only")
	flags.Int64Var(&o.user, "user", 0, "with --probe: also show the departments and the status of this Beisen UserID")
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
	case !o.probe:
		fmt.Fprintln(output, "请指定 --probe。")
		return 2
	case o.user < 0:
		fmt.Fprintln(output, "--user 必须是北森的 UserID。")
		return 2
	}
	if err := execute(o); err != nil {
		var public publicError
		switch {
		case errors.Is(err, errStepFailed):
			fmt.Fprintln(output, "核对没有完成。")
		case errors.As(err, &public):
			fmt.Fprintln(output, "无法运行：", public.Error())
		default:
			fmt.Fprintln(output, "无法运行：请检查配置文件和数据库连接；为安全起见不显示详情。")
		}
		return 1
	}
	fmt.Fprintln(output, "核对完成。")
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
	source, _, err := integration.NewBeisenClient(global.GVA_DB, o.beisen)
	if err != nil {
		return publicError{err}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	return probe(ctx, os.Stdout, source, o.user, time.Now())
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, execute)) }
