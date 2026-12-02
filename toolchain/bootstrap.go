//go:build ignore

package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/riidii-md/pakuvalnia-go/internal/bootstrap"
)

func main() {
	root := flag.String("root", ".", "engine source root")
	parent := flag.String("parent", os.TempDir(), "parent for a new private tool installation")
	version := flag.String("engine-version", "dev", "fixed source tag or local development identity")
	githubPath := flag.String("github-path", "", "optional GitHub PATH command file")
	flag.Parse()
	directory, err := bootstrap.Setup(context.Background(), *root, *parent, *version, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *githubPath != "" {
		file, err := os.OpenFile(*githubPath, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot update GitHub PATH file")
			os.Exit(1)
		}
		_, writeErr := fmt.Fprintln(file, directory)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			fmt.Fprintln(os.Stderr, "cannot update GitHub PATH file")
			os.Exit(1)
		}
	}
	fmt.Println(directory)
}
