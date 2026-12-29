package main

import (
	"os"

	"github.com/Kut1nashi/winpeek/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
