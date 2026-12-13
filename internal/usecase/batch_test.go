package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/EdamAme-x/simple-obs-cli/internal/obstest"
	"github.com/EdamAme-x/simple-obs-cli/internal/usecase"
)

func TestRunBatch(t *testing.T) {
	s, obs := dialObs(t)
	ctx := obstest.Context(t)
	exec := int64(1)
	res, err := usecase.RunBatch(ctx, obs, []usecase.BatchRequest{
		{RequestType: "GetVersion"},
		{RequestType: "SetInputMute", RequestID: "m", RequestData: map[string]any{"inputName": "Mic", "inputMuted": true}},
	}, usecase.BatchOptions{HaltOnFailure: true, ExecutionType: &exec})
	if err != nil || len(res) != 2 || res[1].RequestID != "m" || !res[1].RequestStatus.Result {
		t.Fatalf("%+v %v", res, err)
	}
	if b := s.Batches()[0]; b["haltOnFailure"] != true || b["executionType"] != float64(1) {
		t.Fatalf("%v", b)
	}
	// The first failure is reported with the results.
	res, err = usecase.RunBatch(ctx, obs, []usecase.BatchRequest{{RequestType: "GetVersion"}, {RequestType: "Nope"}}, usecase.BatchOptions{})
	var bf *usecase.BatchFailure
	if !errors.As(err, &bf) || bf.Index != 1 || len(res) != 2 || !strings.Contains(err.Error(), "request 2 (Nope) failed (code 204): Your request type") {
		t.Fatalf("%+v %v", res, err)
	}
	if b := s.Batches()[1]; b["haltOnFailure"] != nil || b["executionType"] != nil {
		t.Fatalf("defaults sent: %v", b)
	}
	if (&usecase.BatchFailure{Result: usecase.BatchResult{RequestType: "X"}}).Error() != "request 1 (X) failed (code 0)" {
		t.Fatal("message without comment")
	}
}

type sendOBS struct {
	fakeOBS
	reply string
	err   error
	sent  []string
}

func (s *sendOBS) Send(_ context.Context, m json.RawMessage) (json.RawMessage, error) {
	s.sent = append(s.sent, string(m))
	return json.RawMessage(s.reply), s.err
}

func TestRunBatchErrors(t *testing.T) {
	if _, err := usecase.RunBatch(context.Background(), &sendOBS{err: errors.New("gone")}, nil, usecase.BatchOptions{}); err == nil || err.Error() != "gone" {
		t.Fatal(err)
	}
	if _, err := usecase.RunBatch(context.Background(), &sendOBS{reply: "not json"}, nil, usecase.BatchOptions{}); err == nil {
		t.Fatal("invalid reply accepted")
	}
	if _, err := usecase.RunBatch(context.Background(), &sendOBS{}, []usecase.BatchRequest{{RequestData: map[string]any{"x": make(chan int)}}}, usecase.BatchOptions{}); err == nil {
		t.Fatal("unencodable request accepted")
	}
}

func TestResubscribe(t *testing.T) {
	s, obs := dialObs(t)
	if err := usecase.Resubscribe(obstest.Context(t), obs, 1<<16); err != nil {
		t.Fatal(err)
	}
	if ids := s.Identifies(); ids[len(ids)-1]["eventSubscriptions"] != float64(1<<16) {
		t.Fatalf("%v", ids)
	}
	f := &sendOBS{err: errors.New("x")}
	if err := usecase.Resubscribe(context.Background(), f, 3); err == nil || f.sent[0] != `{"d":{"eventSubscriptions":3},"op":3}` {
		t.Fatalf("%v %v", err, f.sent)
	}
}
