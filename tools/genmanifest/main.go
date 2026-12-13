// Command genmanifest writes the update manifest for a release from goreleaser's checksums.txt.
//
//	genmanifest -version v1.2.3 -checksums dist/checksums.txt \
//	  -download https://github.com/OWNER/REPO/releases/download/v1.2.3 > manifest.json
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/release"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "genmanifest:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("genmanifest", flag.ContinueOnError)
	version := fs.String("version", "", "release tag, e.g. v1.2.3")
	checksums := fs.String("checksums", "", "path to checksums.txt")
	download := fs.String("download", "", "base URL the binaries are downloaded from")
	published := fs.String("published", "", "RFC3339 publish time (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *version == "" || *checksums == "" || *download == "" {
		return fmt.Errorf("-version, -checksums and -download are required")
	}
	t := time.Now()
	if *published != "" {
		var err error
		if t, err = time.Parse(time.RFC3339, *published); err != nil {
			return err
		}
	}
	f, err := os.Open(*checksums)
	if err != nil {
		return err
	}
	defer f.Close()
	m, err := release.FromChecksums(*version, *download, f, t)
	if err != nil {
		return err
	}
	_, err = out.Write(m.Encode())
	return err
}
