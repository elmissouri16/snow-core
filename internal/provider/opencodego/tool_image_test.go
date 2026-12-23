package opencodego

import (
	"strings"
	"testing"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// Tool images follow the whole batch of results, so calls and results stay adjacent.
func TestToolImagesFollowTheToolResults(t *testing.T) {
	result := func(id string) protocol.Message {
		return protocol.Message{Role: protocol.RoleTool, ToolCallID: id, Content: []protocol.ContentBlock{
			protocol.NewTextBlock("shot " + id), {Type: protocol.BlockImage, MIMEType: "image/png", Data: []byte("png")},
		}}
	}
	provider, err := New(Config{DefaultModel: "m"})
	if err != nil {
		t.Fatal(err)
	}
	body, err := provider.buildBody(protocol.ChatRequest{Model: protocol.Model{ID: "m", SupportsTools: true}, Messages: []protocol.Message{result("a"), result("b")}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	last, image := strings.LastIndex(text, `"role":"tool"`), strings.Index(text, `"image_url"`)
	if image < 0 || image < last || strings.Count(text, `"url":"data:image/png;base64,`) != 2 {
		t.Fatalf("body = %s", text)
	}
}
