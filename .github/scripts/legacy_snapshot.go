//go:build ignore

package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/riidii-md/pakuvalnia-go/internal/goreleaser"
)

func main() {
	root := flag.String("root", ".", "consumer checkout")
	config := flag.String("config", ".goreleaser.yml", "contained legacy config")
	output := flag.String("output", "comparison", "new comparison evidence directory")
	repo := flag.String("repository", "", "owner/repository identity")
	flag.Parse()
	_, err := goreleaser.LegacySnapshot(context.Background(), goreleaser.LegacyOptions{Root: *root, Config: *config, Output: *output, Repository: *repo})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("isolated legacy comparison evidence written; no publication attempted")
}
