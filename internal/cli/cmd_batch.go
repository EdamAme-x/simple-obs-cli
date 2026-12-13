package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/kballard/go-shellquote"

	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

var batchCmd = &command{
	name:    "batch",
	args:    "[requests...|-|@file]",
	summary: "Send several requests in one RequestBatch (one round trip, optionally frame-timed)",
	help: `Each argument is one request written as on the command line; - reads them
from stdin and @file from a file, one per line (# starts a comment):

  get-version
  set-input-mute Mic true
  sleep sleepMillis=500
  set-current-program-scene --scene-name "Scene 2"

Input may also be JSON: an array of {"requestType", "requestData"} objects, or
a whole RequestBatch payload {"requests": [...], "haltOnFailure": ..., "executionType": ...}.

  --halt-on-failure        stop at the first failed request
  --execution-type TYPE    serial-realtime (default), serial-frame or parallel
                           (names from the protocol description; numbers also work)

Prints the results as OBS returns them. Exits 4 if a request failed.

Examples:
  obs-cli batch get-version "get-scene-list"
  printf 'start-record\nsleep sleepMillis=3000\nstop-record\n' | obs-cli batch -
  obs-cli batch --execution-type serial-frame @intro.txt
`,
	run: func(a *App, ctx context.Context, e *env, args []string) error {
		halt, execType, inputs, err := batchFlags(args)
		if err != nil {
			return err
		}
		texts, err := a.batchTexts(inputs)
		if err != nil {
			return err
		}
		sess, ctx, done, err := a.session(ctx, e, true)
		if err != nil {
			return err
		}
		defer done()
		reqs, opt, err := parseBatch(sess, texts, a.Stdin)
		if err != nil {
			return usageError{err}
		}
		if halt {
			opt.HaltOnFailure = true
		}
		if execType != "" {
			v, err := enumOrNumber(sess, "RequestBatchExecutionType", execType)
			if err != nil {
				return usageError{err}
			}
			opt.ExecutionType = &v
		}
		results, err := usecase.RunBatch(ctx, sess.OBS, reqs, opt)
		if results != nil {
			if perr := e.out.Value(results); perr != nil {
				return perr
			}
		}
		return err
	},
}

func batchFlags(args []string) (halt bool, execType string, rest []string, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--halt-on-failure":
			halt = true
		case a == "--execution-type" && i+1 < len(args):
			i++
			execType = args[i]
		case strings.HasPrefix(a, "--execution-type="):
			execType = strings.TrimPrefix(a, "--execution-type=")
		case a == "--execution-type":
			return false, "", nil, usagef("--execution-type needs a value")
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) == 0 {
		return false, "", nil, usagef("usage: obs-cli batch [--halt-on-failure] [--execution-type T] <requests...|-|@file>")
	}
	return halt, execType, rest, nil
}

// batchTexts reads @file arguments; "-" stays a marker for stdin.
func (a *App) batchTexts(inputs []string) ([]string, error) {
	out := make([]string, 0, len(inputs))
	for _, in := range inputs {
		if path, ok := strings.CutPrefix(in, "@"); ok {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			in = string(b)
		}
		out = append(out, in)
	}
	return out, nil
}

// parseBatch turns texts (lines, JSON or "-" for stdin) into batch requests.
func parseBatch(sess *usecase.Session, texts []string, stdin io.Reader) ([]usecase.BatchRequest, usecase.BatchOptions, error) {
	var reqs []usecase.BatchRequest
	var opt usecase.BatchOptions
	for _, t := range texts {
		if t == "-" {
			if stdin == nil {
				return nil, opt, fmt.Errorf("no stdin")
			}
			b, err := io.ReadAll(stdin)
			if err != nil {
				return nil, opt, err
			}
			t = string(b)
		}
		trimmed := strings.TrimSpace(t)
		switch {
		case strings.HasPrefix(trimmed, "["), strings.HasPrefix(trimmed, "{"):
			r, o, err := batchJSON(sess, trimmed)
			if err != nil {
				return nil, opt, err
			}
			reqs = append(reqs, r...)
			opt.HaltOnFailure = opt.HaltOnFailure || o.HaltOnFailure
			if o.ExecutionType != nil {
				opt.ExecutionType = o.ExecutionType
			}
		default:
			for n, line := range strings.Split(t, "\n") {
				r, ok, err := batchLine(sess, line)
				if err != nil {
					if strings.Contains(t, "\n") {
						return nil, opt, fmt.Errorf("line %d: %w", n+1, err)
					}
					return nil, opt, err
				}
				if ok {
					reqs = append(reqs, r)
				}
			}
		}
	}
	if len(reqs) == 0 {
		return nil, opt, fmt.Errorf("no requests")
	}
	return reqs, opt, nil
}

// batchLine parses one command-line style request; ok is false for blank lines and comments.
func batchLine(sess *usecase.Session, line string) (usecase.BatchRequest, bool, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return usecase.BatchRequest{}, false, nil
	}
	words, err := shellquote.Split(line)
	if err != nil {
		return usecase.BatchRequest{}, false, err
	}
	if len(words) == 0 {
		return usecase.BatchRequest{}, false, nil
	}
	name, args := words[0], words[1:]
	exact := false
	if name == "call" && len(args) > 0 {
		name, args, exact = args[0], args[1:], true
	}
	req := sess.Resolve(name, true)
	if exact && req.Spec == nil {
		req.Type = name
	}
	data, err := BuildData(req.Spec, args, nil)
	if err != nil {
		return usecase.BatchRequest{}, false, err
	}
	if len(data) == 0 {
		data = nil
	}
	return usecase.BatchRequest{RequestType: req.Type, RequestData: data}, true, nil
}

// batchJSON reads an array of requests or a RequestBatch payload. Request
// names are resolved like command names; requestData is sent untouched.
func batchJSON(sess *usecase.Session, text string) ([]usecase.BatchRequest, usecase.BatchOptions, error) {
	var opt usecase.BatchOptions
	var payload struct {
		Requests      []usecase.BatchRequest `json:"requests"`
		HaltOnFailure bool                   `json:"haltOnFailure"`
		ExecutionType *int64                 `json:"executionType"`
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.UseNumber()
	var err error
	if strings.HasPrefix(text, "[") {
		err = dec.Decode(&payload.Requests)
	} else {
		err = dec.Decode(&payload)
	}
	if err != nil {
		return nil, opt, fmt.Errorf("invalid batch JSON: %w", err)
	}
	for i := range payload.Requests {
		r := &payload.Requests[i]
		if r.RequestType == "" {
			return nil, opt, fmt.Errorf("request %d has no requestType", i+1)
		}
		// Known names in any spelling; anything else is sent exactly as written.
		if res := sess.Resolve(r.RequestType, true); res.Spec != nil || usecase.IsKnown(nil, sess.Server.AvailableRequests, res.Type) {
			r.RequestType = res.Type
		}
	}
	opt.HaltOnFailure, opt.ExecutionType = payload.HaltOnFailure, payload.ExecutionType
	return payload.Requests, opt, nil
}

// enumOrNumber resolves an identifier of a protocol enum, or a plain number.
func enumOrNumber(sess *usecase.Session, enumType, s string) (int64, error) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, nil
	}
	p := sess.Protocol()
	if v, ok := p.EnumValue(enumType, s); ok {
		return v, nil
	}
	if names := p.EnumNames(enumType); len(names) > 0 {
		return 0, fmt.Errorf("unknown %s %q (one of: %s, or a number)", enumType, s, strings.Join(names, ", "))
	}
	return 0, fmt.Errorf("unknown %s %q: give a number (no protocol description available)", enumType, s)
}
