package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var shotCmd = &command{
	name:    "shot",
	args:    "[file] [source]",
	summary: "Save a screenshot of a scene or source (default: screenshot.png, current scene)",
	help: `The image format follows the file extension (png, jpg, webp, bmp, ...).
The source defaults to the current program scene; words after the file are joined.

Examples:
  obs-cli shot
  obs-cli shot out.jpg "Camera"
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		file := "screenshot.png"
		if len(args) > 0 {
			file = args[0]
		}
		source := strings.Join(args[min(1, len(args)):], " ")
		format := strings.TrimPrefix(strings.ToLower(filepath.Ext(file)), ".")
		if format == "" {
			format = "png"
		}
		sess, ctx, done, err := a.session(ctx, e, false)
		if err != nil {
			return err
		}
		defer done()
		img, err := usecase.Screenshot(ctx, sess.OBS, source, format, 0)
		if err != nil {
			return err
		}
		if err := os.WriteFile(file, img, 0o644); err != nil {
			return err
		}
		abs, err := filepath.Abs(file)
		if err != nil {
			abs = file
		}
		return e.out.Message(abs, map[string]any{"path": abs, "bytes": len(img), "format": format})
	},
}
