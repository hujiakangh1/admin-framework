// Command hr-check checks the Beisen connection saved in the admin UI before
// the HR sync is switched on. It never writes to Beisen. Only --stamp writes to
// Kingdee, and nothing but the Beisen IDs a person has confirmed.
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
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
	"go.uber.org/zap"
	"gorm.io/gorm/logger"
)

const runTimeout = 30 * time.Minute

type options struct {
	config string
	beisen uint
	probe  bool
	user   int64
	// compare is the report folder; kingdee and fields go with it.
	compare string
	kingdee uint
	fields  hr.FieldMap
	// stamp holds the confirmed rows to write into this account.
	stamp   *sheet
	account string
}

// publicError marks an error whose text is safe to print.
type publicError struct{ error }

// errStepFailed means the failure has already been printed.
var errStepFailed = errors.New("check failed")

func run(args []string, output io.Writer, execute func(options) error) int {
	var o options
	var fieldFile, stampFile string
	flags := flag.NewFlagSet("hr-check", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&o.config, "c", "", "configuration file (otherwise use existing bootstrap defaults)")
	flags.UintVar(&o.beisen, "beisen", 0, "saved Beisen connection ID, 0 for the default connection")
	flags.BoolVar(&o.probe, "probe", false, "check how the Beisen endpoints really behave; prints counts and codes only")
	flags.Int64Var(&o.user, "user", 0, "with --probe: also show the departments and the status of this Beisen UserID")
	flags.StringVar(&o.compare, "compare", "", "compare departments and employees with Kingdee and write CSV files into this folder")
	flags.UintVar(&o.kingdee, "kingdee", 0, "with --compare or --stamp: saved Kingdee connection ID, 0 for the default connection")
	flags.StringVar(&fieldFile, "kingdee-fields", "", "with --compare or --stamp: JSON file replacing the built-in Kingdee form and field names")
	flags.StringVar(&stampFile, "stamp", "", "write the Beisen IDs confirmed in this CSV file of --compare into Kingdee")
	flags.StringVar(&o.account, "confirm-account", "", "account ID of the Kingdee connection, required with --stamp")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	modes := 0
	for _, chosen := range []bool{o.probe, o.compare != "", stampFile != ""} {
		if chosen {
			modes++
		}
	}
	switch {
	case flags.NArg() != 0:
		fmt.Fprintln(output, "不支持多余的参数。")
		return 2
	case modes != 1:
		fmt.Fprintln(output, "请指定 --probe、--compare <目录> 或 --stamp <文件>，每次只能选一个。")
		return 2
	case o.user != 0 && !o.probe:
		fmt.Fprintln(output, "--user 必须和 --probe 一起使用。")
		return 2
	case o.probe && (o.kingdee != 0 || fieldFile != ""):
		fmt.Fprintln(output, "--kingdee 和 --kingdee-fields 必须和 --compare 或 --stamp 一起使用。")
		return 2
	case stampFile != "" && o.account == "":
		fmt.Fprintln(output, "--stamp 会修改金蝶资料，必须用 --confirm-account 填写账套 ID。")
		return 2
	case stampFile == "" && o.account != "":
		fmt.Fprintln(output, "--confirm-account 必须和 --stamp 一起使用。")
		return 2
	case stampFile != "" && o.beisen != 0:
		fmt.Fprintln(output, "--stamp 不连接北森，不能加 --beisen。")
		return 2
	case o.user < 0:
		fmt.Fprintln(output, "--user 必须是北森的 UserID。")
		return 2
	}
	if !o.probe {
		fields, err := hr.ReadFields(fieldFile)
		if err != nil {
			fmt.Fprintln(output, "金蝶字段文件无效：", err)
			return 2
		}
		o.fields = fields
	}
	if stampFile != "" {
		rows, err := readReport(stampFile)
		if err != nil {
			fmt.Fprintln(output, "确认文件无效：", err)
			return 2
		}
		o.stamp = &rows
	}
	if err := execute(o); err != nil {
		var public publicError
		switch {
		case errors.Is(err, errStepFailed):
			fmt.Fprintln(output, "没有全部完成。")
		case errors.As(err, &public):
			fmt.Fprintln(output, "无法运行：", public.Error())
		default:
			fmt.Fprintln(output, "无法运行：请检查配置文件和数据库连接；为安全起见不显示详情。")
		}
		return 1
	}
	if o.stamp != nil {
		fmt.Fprintln(output, "写入完成。请重新运行 --compare 核对。")
		return 0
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	if o.stamp != nil {
		target, config, err := integration.NewKingdeeClient(global.GVA_DB, o.kingdee)
		if err != nil {
			return publicError{err}
		}
		if err := checkAccount(config.AccountID, o.account); err != nil {
			return err
		}
		return stamp(ctx, os.Stdout, target, withBeisenID(o.fields, target), *o.stamp)
	}
	source, config, err := integration.NewBeisenClient(global.GVA_DB, o.beisen)
	if err != nil {
		return publicError{err}
	}
	if o.probe {
		connection, err := transport.ParseOptions(config.SystemType, config.ExtraConfigJSON)
		if err != nil {
			return publicError{err}
		}
		return probe(ctx, os.Stdout, source, connection.EmployTypes, o.user, time.Now())
	}
	target, _, err := integration.NewKingdeeClient(global.GVA_DB, o.kingdee)
	if err != nil {
		return publicError{err}
	}
	return compare(ctx, os.Stdout, source, target, withBeisenID(o.fields, target), o.compare, time.Now())
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, execute)) }

// checkAccount comes before every request to Kingdee.
func checkAccount(connection, confirmed string) error {
	if connection == "" || connection != confirmed {
		return publicError{errors.New("--confirm-account 与金蝶连接的账套 ID 不同，没有写入任何资料")}
	}
	return nil
}

// withBeisenID also compares by Beisen ID once the connection names its field.
func withBeisenID(fields hr.FieldMap, target *kingdee.HTTPClient) hr.FieldMap {
	if field, err := target.BeisenIDField(); err == nil {
		fields.Department = fields.Department.WithSource(field)
		fields.Employee = fields.Employee.WithSource(field)
		fields.Position = fields.Position.WithSource(field)
		fields.Assignment = fields.Assignment.WithSource(field)
	}
	return fields
}
