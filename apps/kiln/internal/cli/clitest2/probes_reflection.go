package clitest2

import (
	"strconv"
)

func Ftoa(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
