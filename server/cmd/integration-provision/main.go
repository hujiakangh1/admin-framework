// Command integration-provision appends the integration module's APIs, menus
// and role policies to an existing deployment. Fresh installs get them from
// the regular initializers.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/flipped-aurora/gin-vue-admin/server/core"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/initialize"
	integration "github.com/flipped-aurora/gin-vue-admin/server/service/integration"
	driver "github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
	"gorm.io/gorm/logger"
)

type options struct {
	provision, apply bool
	authority        uint
	config           string
}

func run(args []string, output io.Writer, execute func(options) error) int {
	var o options
	flags := flag.NewFlagSet("integration-provision", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.BoolVar(&o.provision, "provision", false, "append integration APIs, menus and role policies")
	flags.BoolVar(&o.apply, "apply", false, "explicitly allow database changes")
	flags.UintVar(&o.authority, "authority", 888, "target authority ID")
	flags.StringVar(&o.config, "c", "", "configuration file (otherwise use existing bootstrap defaults)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || !o.provision || o.authority == 0 {
		fmt.Fprintln(output, "Specify --provision with a nonzero --authority.")
		return 2
	}
	fmt.Fprintf(output, "Integration changes: provision=%t authority=%d\n", o.provision, o.authority)
	if !o.apply {
		fmt.Fprintln(output, "No database accessed. Add --apply to execute these changes.")
		return 2
	}
	if err := execute(o); err != nil {
		var mysqlError *driver.MySQLError
		if errors.As(err, &mysqlError) {
			hint := "check database readiness and schema compatibility"
			switch mysqlError.Number {
			case 1044, 1142, 1143:
				hint = "database account lacks required privileges"
			case 1045:
				hint = "database authentication failed"
			case 1049:
				hint = "configured database does not exist"
			}
			fmt.Fprintf(output, "Integration provisioning failed. MySQL error %d: %s; no connection details are printed.\n", mysqlError.Number, hint)
		} else {
			fmt.Fprintln(output, "Integration provisioning failed. Check configuration, database readiness and that the authority exists; no connection details are printed.")
		}
		return 1
	}
	fmt.Fprintln(output, "Integration provisioning complete. Restart the API service to load the new policies.")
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
	p := integration.NewProvisioner(global.GVA_DB, o.authority)
	// This one-shot process has no serving enforcer; the API process must
	// restart after provisioning to load its persisted policies.
	p.SetPolicyReloader(func() error { return nil })
	return p.Apply(context.Background())
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, execute)) }
