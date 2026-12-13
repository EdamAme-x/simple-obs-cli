package cli

import (
	"context"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var statusCmd = &command{
	name:    "status",
	summary: "Show OBS version, current scene, streaming/recording state, FPS and CPU",
	help: `Prints a JSON summary built from several requests.

Example:
  obs-cli status
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		if len(args) > 0 {
			return usagef("usage: obs-cli status")
		}
		sess, ctx, done, err := a.session(ctx, e, false)
		if err != nil {
			return err
		}
		defer done()
		st, err := usecase.GetStatus(ctx, sess.OBS)
		if err != nil {
			return err
		}
		return e.out.Value(st)
	},
}
