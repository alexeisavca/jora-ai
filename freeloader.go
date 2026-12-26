package main

import (
	"context"
	"fmt"

	"google.golang.org/genai"
)

type FreeloaderSession struct {
	client  *genai.Client
	history []*genai.Content
}

func NewFreeloaderSession(client *genai.Client) *FreeloaderSession {
	return &FreeloaderSession{
		client:  client,
		history: []*genai.Content{},
	}
}

func (f FreeloaderSession) tryModel(model string, res chan<- string) ([]*genai.Part, error) {
	var modelParts []*genai.Part
	respText := ""
	cfg := &genai.GenerateContentConfig{
		Tools: []*genai.Tool{
			// {GoogleSearch: &genai.GoogleSearch{}}, // Live web search
			{URLContext: &genai.URLContext{}}, // Fetch & read specific URLs in prompts
		},
	}

	respStream := f.client.Models.GenerateContentStream(context.Background(), model, f.history, cfg)
	for chunk, err := range respStream {
		if err != nil {
			res <- fmt.Sprintf("Ceva huinea: %v", err)
			fmt.Printf("\nCeva huinea: %v", err)
			return modelParts, err
		}

		respText += chunk.Text()
		res <- respText

		if len(chunk.Candidates) > 0 && chunk.Candidates[0].Content != nil {
			for _, part := range chunk.Candidates[0].Content.Parts {
				if part.Thought {
					fmt.Printf("\nThought: %s", part.Text)
					continue
				}
				fmt.Printf("\nOutput: %s", part.Text)

				modelParts = append(modelParts, part)
			}
		}
	}

	return modelParts, nil
}

func (f *FreeloaderSession) Ask(q string) (chan string, error) {
	res := make(chan string)
	models := []string{"gemini-4-hydrogen", "gemini-helium", "gemini-3.8-flash", "gemini-3.6-flash", "gemini-3.5-flash-lite",
		"gemini-3.1-flash-lite", "gemini-3-flash-preview"}

	go func() {
		res <- "Combombulating"
		f.history = append(f.history, genai.NewContentFromParts([]*genai.Part{
			genai.NewPartFromText(q),
		}, genai.RoleUser))

		for _, m := range models {
			res <- m
			modelParts, err := f.tryModel(m, res)
			if err == nil {
				f.history = append(f.history, &genai.Content{
					Role:  genai.RoleModel,
					Parts: modelParts,
				})
				break
			}
		}

		close(res)
	}()

	return res, nil
}
