package llm

import (
	"context"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// Check asks the API about the configured model (GET /v1/models/{model}).
// The request is free and generates nothing, yet it proves the key is
// accepted and the model name exists. Errors go through classify like any
// other call, so a refused key comes back as upstream.ErrAuth and a wrong
// model name as upstream.ErrModelUnknown. Credit is not
// checked: the API only tells about it when a message is sent.
func (c *Claude) Check(ctx context.Context) error {
	if _, err := c.client.Models.Get(ctx, c.model, anthropic.ModelGetParams{}); err != nil {
		return classify(fmt.Errorf("checking Claude: %w", err))
	}
	return nil
}
