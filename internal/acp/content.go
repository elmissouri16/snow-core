package acp

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	sdk "github.com/coder/acp-go-sdk"

	publicmcp "github.com/elmissouri16/snow-core/pkg/mcp"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// promptContent converts one editor message. Text and file mentions keep their
// order; attached file contents follow the message as labeled data.
func promptContent(blocks []sdk.ContentBlock) (string, []protocol.ContentBlock, error) {
	var text, attached strings.Builder
	var images []protocol.ContentBlock
	for _, block := range blocks {
		switch {
		case block.Text != nil:
			text.WriteString(block.Text.Text)
		case block.ResourceLink != nil:
			writeMention(&text, block.ResourceLink.Name, block.ResourceLink.Uri)
		case block.Resource != nil && block.Resource.Resource.TextResourceContents != nil:
			resource := block.Resource.Resource.TextResourceContents
			writeMention(&text, "", resource.Uri)
			fmt.Fprintf(&attached, "\n\n<attached_file path=%q>\n%s\n</attached_file>", localPath(resource.Uri), resource.Text)
		case block.Image != nil:
			image, err := imageBlock(block.Image.MimeType, block.Image.Data)
			if err != nil {
				return "", nil, err
			}
			images = append(images, image)
		case block.Resource != nil && block.Resource.Resource.BlobResourceContents != nil:
			resource := block.Resource.Resource.BlobResourceContents
			mimeType := ""
			if resource.MimeType != nil {
				mimeType = *resource.MimeType
			}
			image, err := imageBlock(mimeType, resource.Blob)
			if err != nil {
				return "", nil, err
			}
			writeMention(&text, "", resource.Uri)
			images = append(images, image)
		default:
			return "", nil, invalidParams("Snow accepts text, text files, and images")
		}
	}
	text.WriteString(attached.String())
	if strings.TrimSpace(text.String()) == "" && len(images) == 0 {
		return "", nil, invalidParams("the message is empty")
	}
	return text.String(), images, nil
}

func imageBlock(mimeType, encoded string) (protocol.ContentBlock, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 || !strings.HasPrefix(mimeType, "image/") {
		return protocol.ContentBlock{}, invalidParams("an attached file is neither text nor a valid image")
	}
	return protocol.ContentBlock{Type: protocol.BlockImage, MIMEType: mimeType, Data: data}, nil
}

func writeMention(b *strings.Builder, name, uri string) {
	path := localPath(uri)
	if name == "" {
		name = path[strings.LastIndexByte(path, '/')+1:]
	}
	fmt.Fprintf(b, "[@%s](%s)", name, path)
}

// localPath turns a file URI into a path, keeping a line fragment such as
// #L10:20. Other URIs are returned unchanged.
func localPath(uri string) string {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" || parsed.Path == "" {
		return uri
	}
	if parsed.Fragment != "" {
		return parsed.Path + "#" + parsed.Fragment
	}
	return parsed.Path
}

// mcpServers converts the editor's servers for one conversation. A server with
// the same name as one in Snow's settings replaces it for that conversation.
func mcpServers(servers []sdk.McpServer) ([]publicmcp.ServerSpec, error) {
	specs := make([]publicmcp.ServerSpec, 0, len(servers))
	seen := make(map[string]bool, len(servers))
	for _, server := range servers {
		var spec publicmcp.ServerSpec
		switch {
		case server.Stdio != nil:
			spec = publicmcp.ServerSpec{
				ID: server.Stdio.Name, Transport: publicmcp.TransportStdio,
				Command: server.Stdio.Command, Args: server.Stdio.Args, Env: make(map[string]string, len(server.Stdio.Env)),
			}
			for _, variable := range server.Stdio.Env {
				spec.Env[variable.Name] = variable.Value
			}
		case server.Http != nil:
			spec = publicmcp.ServerSpec{
				ID: server.Http.Name, Transport: publicmcp.TransportStreamableHTTP,
				URL: server.Http.Url, Headers: headerValues(server.Http.Headers),
			}
		case server.Sse != nil:
			spec = publicmcp.ServerSpec{
				ID: server.Sse.Name, Transport: publicmcp.TransportSSE,
				URL: server.Sse.Url, Headers: headerValues(server.Sse.Headers),
			}
		default:
			return nil, invalidParams("Snow supports stdio, HTTP, and SSE MCP servers")
		}
		name := spec.ID
		spec.ID = serverID(name)
		if err := spec.Validate(); err != nil || seen[spec.ID] {
			return nil, invalidParams(fmt.Sprintf("the MCP server %q is not valid or appears twice", name))
		}
		seen[spec.ID] = true
		specs = append(specs, spec)
	}
	return specs, nil
}

func headerValues(headers []sdk.HttpHeader) map[string]string {
	values := make(map[string]string, len(headers))
	for _, header := range headers {
		values[header.Name] = header.Value
	}
	return values
}

// serverID fits a display name into Snow's MCP identifier format.
func serverID(name string) string {
	id := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.ToLower(name))
	id = strings.Trim(id, "-_")
	return id[:min(len(id), 64)]
}
