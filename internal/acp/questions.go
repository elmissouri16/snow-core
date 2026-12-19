package acp

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	sdk "github.com/coder/acp-go-sdk"

	"github.com/elmissouri16/snow-core/internal/userinput"
	"github.com/elmissouri16/snow-core/pkg/protocol"
)

// otherSuffix names the free-form field beside a question's choices.
const otherSuffix = "_other"

// askQuestions shows Snow's questions as one form in the editor.
func (c *conversation) askQuestions(ctx context.Context, request protocol.UserInputRequest) (protocol.UserInputResponse, error) {
	c.drain(ctx)
	form := &sdk.CreateElicitationForm{
		Mode: "form", Message: questionSummary(request.Questions),
		RequestedSchema: questionSchema(request.Questions),
		Session:         &sdk.ElicitationSessionScope{SessionId: c.id},
	}
	if id, ok := c.toolCalls.id(request.ToolCallID); ok {
		form.Session.ToolCallId = &id
	}
	result, err := c.server.conn.CreateElicitation(ctx, sdk.CreateElicitationRequest{Form: form})
	if err != nil {
		return protocol.UserInputResponse{}, err
	}
	if result.Accept == nil {
		return protocol.UserInputResponse{}, userinput.ErrRejected
	}
	response := protocol.UserInputResponse{RequestID: request.ID}
	for _, question := range request.Questions {
		answer := ""
		for _, field := range []string{question.ID + otherSuffix, question.ID} {
			if value := result.Accept.Content[field].String; answer == "" && value != nil {
				answer = strings.TrimSpace(string(*value))
			}
		}
		if answer == "" {
			return protocol.UserInputResponse{}, fmt.Errorf("%w: %q was left open", userinput.ErrRejected, question.Question)
		}
		response.Answers = append(response.Answers, protocol.UserInputAnswer{QuestionID: question.ID, Answer: answer})
	}
	return response, nil
}

func questionSummary(questions []protocol.UserInputQuestion) string {
	if len(questions) == 1 {
		return questions[0].Question
	}
	return "Snow has some questions."
}

func questionSchema(questions []protocol.UserInputQuestion) sdk.ElicitationSchema {
	schema := sdk.ElicitationSchema{Type: sdk.ElicitationSchemaTypeObject, Properties: make(map[string]sdk.ElicitationPropertySchema)}
	for _, question := range questions {
		field := &sdk.ElicitationPropertySchemaString{
			Type: "string", Title: sdk.Ptr(cmp.Or(question.Header, question.Question)), Description: sdk.Ptr(question.Question),
		}
		for _, option := range question.Options {
			choice := sdk.EnumOption{Const: option.Label, Title: option.Label}
			if option.Description != "" {
				choice.Description = sdk.Ptr(option.Description)
			}
			field.OneOf = append(field.OneOf, choice)
		}
		schema.Properties[question.ID] = sdk.ElicitationPropertySchema{String: field}
		if len(question.Options) == 0 || question.ChoicesOnly {
			schema.Required = append(schema.Required, question.ID)
			continue
		}
		schema.Properties[question.ID+otherSuffix] = sdk.ElicitationPropertySchema{String: &sdk.ElicitationPropertySchemaString{
			Type: "string", Title: sdk.Ptr("Other answer"), Description: sdk.Ptr("Used instead of a choice above."),
		}}
	}
	return schema
}
