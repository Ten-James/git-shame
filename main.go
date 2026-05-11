package main

import (
	"fmt"
	"os"

	"git-shame/internal/gitshame"
)

func main() {
	if err := gitshame.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
