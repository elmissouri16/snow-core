package mcp

import (
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestImageDoesNotCrowdOutText(t *testing.T) {
	image := protocol.ContentBlock{Type: protocol.BlockImage, MIMEType: "image/png", Data: make([]byte, 100)}
	got := boundBlocks([]protocol.ContentBlock{image, protocol.NewTextBlock("after")}, 10)
	if len(got) != 2 || got[0].Type != protocol.BlockImage || got[1].Text != "after" {
		t.Fatalf("blocks = %+v", got)
	}
}
