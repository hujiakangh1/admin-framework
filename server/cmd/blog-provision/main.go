package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/flipped-aurora/gin-vue-admin/server/core"
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/initialize"
	blogService "github.com/flipped-aurora/gin-vue-admin/server/service/blog"
	_ "go.uber.org/automaxprocs"
	"go.uber.org/zap"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, output io.Writer) int {
	flags := flag.NewFlagSet("blog-provision", flag.ContinueOnError)
	flags.SetOutput(output)
	migrate := flags.Bool("migrate", false, "migrate Blog tables")
	provision := flags.Bool("provision", false, "provision Blog metadata")
	authority := flags.Uint("authority", 888, "Blog authority ID")
	apply := flags.Bool("apply", false, "apply requested mutations")
	configPath := flags.String("c", "", "choose config file")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if !*migrate && !*provision {
		fmt.Fprintln(output, "choose --migrate and/or --provision")
		return 2
	}

	fmt.Fprintln(output, "intended actions:")
	if *migrate {
		fmt.Fprintln(output, "- migrate Blog tables")
	}
	if *provision {
		fmt.Fprintf(output, "- provision Blog metadata for authority %d\n", *authority)
	}
	if *authority != 888 {
		fmt.Fprintf(output, "- explicit non-default authority: %d\n", *authority)
	}
	if !*apply {
		fmt.Fprintln(output, "--apply is required; no changes were made")
		return 2
	}

	originalArgs := os.Args
	os.Args = []string{originalArgs[0]}
	if *configPath != "" {
		os.Args = append(os.Args, "-c", *configPath)
	}
	defer func() { os.Args = originalArgs }()
	// core.Viper owns the application-wide configuration bootstrap and parses -c.
	global.GVA_VP = core.Viper()
	initialize.OtherInit()
	global.GVA_LOG = core.Zap()
	zap.ReplaceGlobals(global.GVA_LOG)
	global.GVA_DB = initialize.Gorm()
	if global.GVA_DB == nil {
		fmt.Fprintln(output, "database initialization failed")
		return 1
	}
	sqlDB, err := global.GVA_DB.DB()
	if err != nil {
		fmt.Fprintf(output, "get SQL DB: %v\n", err)
		return 1
	}
	defer sqlDB.Close()

	provisioner := blogService.NewProvisioner(global.GVA_DB, *authority)
	ctx := context.Background()
	if *migrate {
		if err := provisioner.Migrate(ctx); err != nil {
			fmt.Fprintf(output, "migrate Blog tables: %v\n", err)
			return 1
		}
	}
	if *provision {
		if err := provisioner.Apply(ctx); err != nil {
			fmt.Fprintf(output, "provision Blog metadata: %v\n", err)
			return 1
		}
	}
	fmt.Fprintln(output, "Blog provisioning completed")
	return 0
}
