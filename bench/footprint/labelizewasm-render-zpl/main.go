package main

import (
	"github.com/ZhijieGears/printcmd/bench/adapt/labelizewasm"
	"github.com/ZhijieGears/printcmd/bench/footprint/measure"
)

func main() { measure.Run("render-zpl", labelizewasm.Prepare, labelizewasm.Run) }
