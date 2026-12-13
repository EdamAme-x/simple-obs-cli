package usecase

import (
	"context"
	"encoding/json"
	"fmt"
)

// BatchRequest is one request of a RequestBatch.
type BatchRequest struct {
	RequestType string         `json:"requestType"`
	RequestID   string         `json:"requestId,omitempty"`
	RequestData map[string]any `json:"requestData,omitempty"`
}

// BatchOptions are the optional RequestBatch fields; nil leaves OBS's default.
type BatchOptions struct {
	HaltOnFailure bool
	ExecutionType *int64
}

// BatchResult is one result of a RequestBatch, as OBS sent it.
type BatchResult struct {
	RequestType   string `json:"requestType"`
	RequestID     string `json:"requestId,omitempty"`
	RequestStatus struct {
		Result  bool   `json:"result"`
		Code    int    `json:"code"`
		Comment string `json:"comment,omitempty"`
	} `json:"requestStatus"`
	ResponseData json.RawMessage `json:"responseData,omitempty"`
}

// BatchFailure reports the first failed request of a batch.
type BatchFailure struct {
	Index  int
	Result BatchResult
}

func (e *BatchFailure) Error() string {
	r := e.Result
	msg := fmt.Sprintf("request %d (%s) failed (code %d)", e.Index+1, r.RequestType, r.RequestStatus.Code)
	if r.RequestStatus.Comment != "" {
		msg += ": " + r.RequestStatus.Comment
	}
	return msg
}

// RunBatch sends requests as one RequestBatch (op 8). The results are always
// returned; err is a *BatchFailure when a request failed.
func RunBatch(ctx context.Context, obs OBS, reqs []BatchRequest, opt BatchOptions) ([]BatchResult, error) {
	d := map[string]any{"requests": reqs}
	if opt.HaltOnFailure {
		d["haltOnFailure"] = true
	}
	if opt.ExecutionType != nil {
		d["executionType"] = *opt.ExecutionType
	}
	msg, err := json.Marshal(map[string]any{"op": 8, "d": d})
	if err != nil {
		return nil, err
	}
	reply, err := obs.Send(ctx, msg)
	if err != nil {
		return nil, err
	}
	var m struct {
		D struct {
			Results []BatchResult `json:"results"`
		} `json:"d"`
	}
	if err := json.Unmarshal(reply, &m); err != nil {
		return nil, fmt.Errorf("invalid batch response: %w", err)
	}
	for i, r := range m.D.Results {
		if !r.RequestStatus.Result {
			return m.D.Results, &BatchFailure{Index: i, Result: r}
		}
	}
	return m.D.Results, nil
}

// Resubscribe changes the event subscriptions of an open session (Reidentify, op 3).
func Resubscribe(ctx context.Context, obs OBS, events uint32) error {
	msg, err := json.Marshal(map[string]any{"op": 3, "d": map[string]any{"eventSubscriptions": events}})
	if err != nil {
		return err
	}
	_, err = obs.Send(ctx, msg)
	return err
}
