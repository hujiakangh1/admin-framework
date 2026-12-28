// Command menu-prune removes the retired navigation menus (编程辅助、插件系统、示例文件、
// 服务器状态) from an existing database and moves 媒体库 and 公告管理 under 超级管理员.
// Fresh installs no longer seed these menus, so this is only needed once per deployment.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/flipped-aurora/gin-vue-admin/server/core"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/initialize"
	systemService "github.com/flipped-aurora/gin-vue-admin/server/service/system"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type options struct {
	apply  bool
	config string
}

type executor func(options, func(*gorm.DB) error) error

func run(args []string, output io.Writer, execute executor) int {
	var o options
	flags := flag.NewFlagSet("menu-prune", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.BoolVar(&o.apply, "apply", false, "delete the retired menus (without it only a preview is printed)")
	flags.StringVar(&o.config, "c", "", "configuration file (otherwise use existing bootstrap defaults)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(output, "Unexpected arguments; use --apply and optionally -c <config>.")
		return 2
	}
	err := execute(o, func(db *gorm.DB) error {
		var (
			plan systemService.MenuPrunePlan
			err  error
		)
		if o.apply {
			plan, err = systemService.PruneRetiredMenus(db)
		} else {
			plan, err = systemService.PlanRetiredMenuPrune(db)
		}
		if err != nil {
			return err
		}
		report(output, plan, o.apply)
		return nil
	})
	if err != nil {
		fmt.Fprintln(output, "Menu prune failed. Check configuration and database readiness; no connection details are printed.")
		return 1
	}
	return 0
}

func report(output io.Writer, plan systemService.MenuPrunePlan, applied bool) {
	verb := "Would delete"
	if applied {
		verb = "Deleted"
	}
	fmt.Fprintf(output, "%s %d menu(s):\n", verb, len(plan.Delete))
	for _, menu := range plan.Delete {
		fmt.Fprintf(output, "  - %s (%s)\n", menu.Title, menu.Name)
	}
	moveVerb := "Would move"
	if applied {
		moveVerb = "Moved"
	}
	for _, menu := range plan.Move {
		fmt.Fprintf(output, "%s %s (%s) under superAdmin.\n", moveVerb, menu.Title, menu.Name)
	}
	if len(plan.ResetAuthorities) > 0 {
		fmt.Fprintf(output, "Default page reset to dashboard for role(s): %v\n", plan.ResetAuthorities)
	}
	if !applied {
		fmt.Fprintln(output, "Preview only. Add --apply to execute these changes.")
	} else {
		fmt.Fprintln(output, "Menu prune complete. Users see the new menu after logging in again.")
	}
}

func execute(o options, work func(*gorm.DB) error) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("bootstrap failed: %v", cause)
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
	return work(global.GVA_DB)
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, execute)) }
