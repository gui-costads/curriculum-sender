//go:build integration

package llm

import (
	"context"
	"errors"
	"testing"

	"github.com/gui-costads/curriculum-sender/curriculum-sender-api/internal/domain/tailoring"
)

func TestAskQuestions(t *testing.T) {
	r := sampleRequest(t)
	req := tailoring.QuestionRequest{Resume: r.Resume, Job: r.Job}
	api := &fakeAPI{text: `{"questions":[{"reason":"APIs","question":"What should stand out?"}]}`, stopReason: "end_turn"}

	got, err := api.start(t).AskQuestions(context.Background(), req)
	if err != nil || len(got.List) != 1 || got.List[0].Text != "What should stand out?" || got.Usage.CostMicroUSD != 440 {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, ok := api.body["output_config"].(map[string]any)["format"]; !ok {
		t.Errorf("no output format in %s", api.raw)
	}

	refused := &fakeAPI{stopReason: "refusal"}
	if _, err := refused.start(t).AskQuestions(context.Background(), req); !errors.Is(err, tailoring.ErrQuestionsFailed) {
		t.Errorf("err = %v, want ErrQuestionsFailed", err)
	}
}
