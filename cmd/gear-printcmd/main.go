package main

import (
	"os"

	gearkit "github.com/ZhijieGears/gearkit/go"

	"github.com/ZhijieGears/printcmd"
)

var version = "dev"

func main() {
	os.Exit(gearkit.Main(gearkit.Gear{
		Name: "printcmd", Version: version, Manifest: printcmd.Manifest, Open: printcmd.Open,
	}, os.Args[1:], os.Stdout, os.Stderr))
}
