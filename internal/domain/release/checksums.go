package release

import (
	"bufio"
	"io"
	"strings"
	"time"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/valid"
)

// FromChecksums builds a manifest from goreleaser's checksums.txt
// ("<sha256>  obs-cli_<os>_<arch>[.exe]" per line; other files are ignored).
func FromChecksums(version, downloadBase string, checksums io.Reader, publishedAt time.Time) (*Manifest, error) {
	m := &Manifest{Version: version, Assets: map[string]Asset{}}
	if !publishedAt.IsZero() {
		m.PublishedAt = publishedAt.UTC().Format(time.RFC3339)
	}
	sc := bufio.NewScanner(checksums)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		sum, name := f[0], strings.TrimPrefix(f[1], "*")
		plat, ok := strings.CutPrefix(strings.TrimSuffix(name, ".exe"), "obs-cli_")
		if !ok || valid.Var("platform", plat, "platform") != nil {
			continue
		}
		m.Assets[plat] = Asset{URL: strings.TrimSuffix(downloadBase, "/") + "/" + name, SHA256: sum}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return m, m.Validate()
}
