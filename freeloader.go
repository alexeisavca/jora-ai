package main

import (
	"context"
	"fmt"
	"log"
	"time"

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

func (f *FreeloaderSession) Ask(q string) (chan string, error) {
	res := make(chan string)

	go func() {
		res <- "Combombulating"
		f.history = append(f.history, genai.NewContentFromParts([]*genai.Part{
			genai.NewPartFromText(q),
		}, genai.RoleUser))

		ctx, _ := context.WithTimeout(context.Background(), 5*time.Second)
		respText := ""
		var modelParts []*genai.Part
		respStream := f.client.Models.GenerateContentStream(ctx, "gemini-3.5-flash-lite", f.history, nil)
		for chunk, err := range respStream {
			if err != nil {
				log.Printf("\nCeva huinea: %v", err)
				continue
			}

			respText += chunk.Text()
			res <- respText

			if len(chunk.Candidates) > 0 && chunk.Candidates[0].Content != nil {
				for _, part := range chunk.Candidates[0].Content.Parts {
					fmt.Print(part.Text)

					modelParts = append(modelParts, part)
				}
			}
		}

		f.history = append(f.history, &genai.Content{
			Role:  genai.RoleModel,
			Parts: modelParts,
		})
		close(res)
	}()

	return res, nil
}
