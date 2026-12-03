//go:build ignore

package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/riidii-md/pakuvalnia-go/internal/execx"
)

func main() {
	repository := flag.String("repository", ".", "disposable caller checkout")
	temp := flag.String("temp", os.TempDir(), "runner temporary directory")
	home := flag.String("home", "", "actual runner user home")
	flag.Parse()
	if *home == "" {
		var err error
		*home, err = os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot resolve runner home")
			os.Exit(1)
		}
	}
	if err := execx.CheckCredentials(context.Background(), *repository, *temp, *home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("credential-file audit passed")
}
