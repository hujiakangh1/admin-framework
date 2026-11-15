package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/flipped-aurora/gin-vue-admin/server/core"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/initialize"
	blog "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	driver "github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
	"gorm.io/gorm/logger"
	"io"
	"os"
)

type options struct {
	migrate, provision, apply bool
	authority                 uint
	config                    string
}

func run(args []string, output io.Writer, execute func(options) error) int {
	var o options
	flags := flag.NewFlagSet("blog-provision", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.BoolVar(&o.migrate, "migrate", false, "create/update only Blog tables")
	flags.BoolVar(&o.provision, "provision", false, "append Blog APIs, menus and role policies")
	flags.BoolVar(&o.apply, "apply", false, "explicitly allow database changes")
	flags.UintVar(&o.authority, "authority", 888, "target authority ID")
	flags.StringVar(&o.config, "c", "", "configuration file (otherwise use existing bootstrap defaults)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || (!o.migrate && !o.provision) || o.authority == 0 {
		fmt.Fprintln(output, "Specify --migrate and/or --provision with a nonzero --authority.")
		return 2
	}
	fmt.Fprintf(output, "Blog changes: migrate=%t provision=%t authority=%d\n", o.migrate, o.provision, o.authority)
	if !o.apply {
		fmt.Fprintln(output, "No database accessed. Add --apply to execute these changes.")
		return 2
	}
	if err := execute(o); err != nil {
		var mysqlError *driver.MySQLError
		if errors.As(err, &mysqlError) {
			hint := "check database readiness and schema compatibility"
			switch mysqlError.Number {
			case 1101, 1067:
				hint = "check schema default-value expressions"
			case 1044, 1142, 1143:
				hint = "database account lacks required privileges"
			case 1045:
				hint = "database authentication failed"
			case 1049:
				hint = "configured database does not exist"
			}
			fmt.Fprintf(output, "Blog provisioning failed. MySQL error %d: %s; no connection details are printed.\n", mysqlError.Number, hint)
		} else {
			fmt.Fprintln(output, "Blog provisioning failed. Check configuration and database readiness; no connection details are printed.")
		}
		return 1
	}
	fmt.Fprintln(output, "Blog provisioning complete.")
	return 0
}
func execute(o options) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			if causeError, ok := cause.(error); ok {
				err = fmt.Errorf("bootstrap failed: %w", causeError)
			} else {
				err = errors.New("bootstrap failed")
			}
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
	p := blog.NewProvisioner(global.GVA_DB, o.authority)
	// This one-shot process has no serving enforcer; the API process must restart
	// after provisioning to load its persisted policies.
	p.SetPolicyReloader(func() error { return nil })
	if o.migrate {
		if err = p.Migrate(context.Background()); err != nil {
			return err
		}
	}
	if o.provision {
		return p.Apply(context.Background())
	}
	return nil
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, execute)) }
