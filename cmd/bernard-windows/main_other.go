//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "Bernard.exe est l'assistant de l'ancien ordinateur sous Windows ; sous Linux, utilisez « bernard ».")
	os.Exit(2)
}
