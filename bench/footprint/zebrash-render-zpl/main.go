package main

import (
	"github.com/ZhijieGears/printcmd/bench/adapt/zebrash"
	"github.com/ZhijieGears/printcmd/bench/footprint/measure"
)

func main() { measure.Run("render-zpl", zebrash.Prepare, zebrash.Run) }
