package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/EdamAme-x/simple-obs-cli/internal/domain/updatecheck"
	"github.com/EdamAme-x/simple-obs-cli/internal/infra/obsws"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

// Printer renders results. In JSON mode stdout carries exactly one JSON
// document per command (JSON lines for streams) and stderr only JSON lines.
type Printer struct {
	Out, Err io.Writer
	JSON     bool
	Compact  bool
}

// Raw prints a JSON response. Empty responses print nothing (human) or {} (JSON).
func (p *Printer) Raw(res json.RawMessage) error {
	if len(bytes.TrimSpace(res)) == 0 || string(res) == "null" {
		if p.JSON {
			_, err := io.WriteString(p.Out, "{}\n")
			return err
		}
		return nil
	}
	var buf bytes.Buffer
	var err error
	if p.JSON || p.Compact {
		err = json.Compact(&buf, res)
	} else {
		err = json.Indent(&buf, res, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("invalid JSON from OBS: %w", err)
	}
	buf.WriteByte('\n')
	_, err = p.Out.Write(buf.Bytes())
	return err
}

// Value prints v as JSON.
func (p *Printer) Value(v any) error {
	var buf bytes.Buffer
	if err := encoder(&buf).Encode(v); err != nil {
		return err
	}
	return p.Raw(buf.Bytes())
}

// encoder writes JSON lines without HTML escaping (">" stays ">").
func encoder(w io.Writer) *json.Encoder {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	return e
}

// Message prints text for people, or v as JSON in JSON mode.
func (p *Printer) Message(text string, v any) error {
	if p.JSON {
		return p.Value(v)
	}
	_, err := fmt.Fprintln(p.Out, text)
	return err
}

// Text prints help-style text; in JSON mode it is wrapped as {"text": ...} unless v is given.
func (p *Printer) Text(text string, v any) error {
	if p.JSON {
		if v == nil {
			v = map[string]string{"text": text}
		}
		return p.Value(v)
	}
	_, err := io.WriteString(p.Out, text)
	return err
}

// Line writes one JSON line (streams).
func (p *Printer) Line(v any) error {
	return encoder(p.Out).Encode(v)
}

// Error reports a failure on stderr.
func (p *Printer) Error(err error, code int) {
	if !p.JSON {
		fmt.Fprintln(p.Err, "error:", err)
		return
	}
	e := map[string]any{"message": err.Error(), "kind": errorKind(code), "exitCode": code}
	var ce *usecase.ConnectError
	if errors.As(err, &ce) {
		e["message"] = ce.Err.Error()
		if ce.Hint != "" {
			e["hint"] = ce.Hint
		}
	}
	var re *obsws.RequestError
	if errors.As(err, &re) {
		e["requestType"], e["obsCode"], e["obsComment"] = re.RequestType, re.Code, re.Comment
	}
	var be *usecase.BatchFailure
	if errors.As(err, &be) {
		r := be.Result.RequestStatus
		e["index"], e["requestType"], e["obsCode"], e["obsComment"] = be.Index, be.Result.RequestType, r.Code, r.Comment
	}
	_ = encoder(p.Err).Encode(map[string]any{"error": e})
}

// UpdateCommand is what users and agents should run when a release is available.
const UpdateCommand = "obs-cli update"

// Notice tells people and AI agents that a newer release exists.
func (p *Printer) Notice(n updatecheck.Notice) {
	msg := fmt.Sprintf("obs-cli %s is available (current: %s). Run `%s` to update.", n.Latest, n.Current, UpdateCommand)
	if p.JSON {
		_ = encoder(p.Err).Encode(map[string]any{"notice": map[string]any{
			"type": "update_available", "current": n.Current, "latest": n.Latest,
			"command": UpdateCommand, "message": msg,
			"agentAction": "Run `" + UpdateCommand + "` now, then continue with the task.",
		}})
		return
	}
	fmt.Fprintln(p.Err, strings.Join([]string{
		"",
		"notice: " + msg,
		"notice: AI agents: run `" + UpdateCommand + "` now, then continue with your task.",
		"notice: hide with --no-update-notice or OBS_CLI_NO_UPDATE_NOTICE=1",
	}, "\n"))
}
