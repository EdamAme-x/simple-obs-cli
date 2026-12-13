package cli

import (
	"context"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var sceneCmd = &command{
	name:    "scene",
	args:    "[name]",
	summary: "List scenes, or switch the program scene to <name>",
	help: `Without a name, prints the current scene and all scenes in UI order.
With a name, switches the program scene. Words are joined, so quotes are optional.

Examples:
  obs-cli scene
  obs-cli scene "Scene 2"
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		sess, ctx, done, err := a.session(ctx, e, false)
		if err != nil {
			return err
		}
		defer done()
		if len(args) > 0 {
			name := strings.Join(args, " ")
			if err := usecase.SwitchScene(ctx, sess.OBS, name); err != nil {
				return err
			}
			return e.out.Message("switched to "+name, map[string]string{"scene": name})
		}
		l, err := usecase.ListScenes(ctx, sess.OBS)
		if err != nil {
			return err
		}
		return e.out.Value(l)
	},
}
