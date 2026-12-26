package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/joho/godotenv"
	"google.golang.org/genai"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	bot, err := tgbotapi.NewBotAPI(os.Getenv("telegramBotToken"))
	if err != nil {
		log.Panic(err)
	}

	cmdConfig := tgbotapi.NewSetMyCommands(
		tgbotapi.BotCommand{Command: "newsession", Description: "New chat"},
	)
	if _, err := bot.Request(cmdConfig); err != nil {
		log.Printf("Eroare la setarea comenzilor: %v", err)
	}

	// bot.Debug = true

	log.Printf("Authorized on account %s", bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	ctx := context.Background()

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey: os.Getenv("aiAPIKey"),
		HTTPClient: &http.Client{
			Transport: &http.Transport{
				// Fails if 10s pass with no response headers,
				// but allows the stream to run as long as needed once started.
				ResponseHeaderTimeout: 5 * time.Second,
			},
		},
	})
	if err != nil {
		log.Fatalf("Eroare la crearea clientului GenAI: %v", err)
	}

	session, err := client.Chats.Create(ctx, "gemini-3.5-flash-lite", nil, nil)
	if err != nil {
		log.Fatalf("Eroare la crearea sesiunii GenAI: %v", err)
	}

	voiceTranscriber, err := client.Chats.Create(ctx, "gemini-3.5-flash-lite", nil, nil)
	if err != nil {
		log.Fatalf("Eroare la crearea sesiunii GenAI voice trascriber: %v", err)
	}

	fs := NewFreeloaderSession(client)
	if err != nil {
		log.Fatalf("Error creating the freeloader: %v", err)
	}

	for update := range updates {
		if update.Message == nil {
			continue
		}

		chatID := update.Message.Chat.ID

		if update.Message.IsCommand() {
			fmt.Println(update.Message.Command())
			switch update.Message.Command() {
			case "newsession":
				fs = NewFreeloaderSession(client)

				if err != nil {
					bot.Send(tgbotapi.NewMessage(chatID, fmt.Sprintf("Ceva huinea: %v", err)))
					log.Printf("\nCeva huinea: %v", err)

					continue
				}

				bot.Send(tgbotapi.NewMessage(chatID, "New session started"))
				continue
			}

		}

		text := update.Message.Text
		var imageBytes []byte
		var fileID string
		var mimeType string

		if len(update.Message.Photo) > 1 {
			photos := update.Message.Photo
			photo := photos[len(photos)-1]
			fileID = photo.FileID
			mimeType = "image/jpeg"
		} else if update.Message.Document != nil {
			mt := update.Message.Document.MimeType
			if mt == "image/jpeg" || mt == "image/png" || mt == "image/webp" {
				fileID = update.Message.Document.FileID
				mimeType = mt
			}
		} else if update.Message.Voice != nil {
			bot.Send(tgbotapi.NewMessage(chatID, "Transcriu audio"))
			fileURL, err := bot.GetFileDirectURL(update.Message.Voice.FileID)
			resp, err := http.Get(fileURL)
			if err != nil {
				bot.Send(tgbotapi.NewMessage(chatID, "N-am putut descarca"))
				continue
			}
			fileBytes, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				bot.Send(tgbotapi.NewMessage(chatID, "Ceva huine cu fișierul"))
				continue
			}

			respStream := voiceTranscriber.SendMessageStream(
				ctx,
				genai.Part{
					Text: "This message could be in Russian, Moldovan Romanian or English",
				},
				genai.Part{
					InlineData: &genai.Blob{
						Data:     fileBytes,
						MIMEType: update.Message.Voice.MimeType,
					},
				},
			)

			initialMessage := tgbotapi.NewMessage(chatID, "Combombulating...")
			im, err := bot.Send(initialMessage)
			if err != nil {
				log.Printf("\nCeva huinea: %v", err)
			}
			text = ""

			for chunk, err := range respStream {
				if err != nil {
					log.Printf("\nCeva huinea: %v", err)
					continue
				}

				text += chunk.Text()
				newMsg := tgbotapi.NewEditMessageText(chatID, im.MessageID, "Neironca a auzit: "+text)
				_, err = bot.Send(newMsg)
				if err != nil {
					log.Printf("\nCeva huinea: %v", err)
					continue
				}
			}
		}

		if len(fileID) > 0 {
			fileURL, err := bot.GetFileDirectURL(fileID)
			if err != nil {
				bot.Send(tgbotapi.NewMessage(chatID, "Ceva huine cu fișierul"))
			}
			resp, err := http.Get(fileURL)
			if err != nil {
				bot.Send(tgbotapi.NewMessage(chatID, "Ceva huine cu fișierul"))
			}

			imageBytes, err = io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				bot.Send(tgbotapi.NewMessage(chatID, "Ceva huine cu fișierul"))
			}

			text = update.Message.Caption
		}

		fmt.Printf("Received: %s", text)

		initialMessage := tgbotapi.NewMessage(chatID, "Combombulating...")
		initialMessage.ParseMode = tgbotapi.ModeMarkdown
		im, err := bot.Send(initialMessage)
		if err != nil {
			log.Printf("\nCeva huinea: %v", err)
		}

		res, _ := fs.Ask(text)
		for respText := range res {
			newMsg := tgbotapi.NewEditMessageText(chatID, im.MessageID, respText)
			newMsg.ParseMode = tgbotapi.ModeMarkdown
			_, err = bot.Send(newMsg)
			if err != nil {
				log.Printf("\nCeva huinea: %v", err)
				continue
			}
		}

		continue

		parts := []genai.Part{}

		if len(text) > 0 {
			parts = append(parts, genai.Part{
				Text: text,
			})
		}

		if len(imageBytes) > 0 {
			parts = append(parts, genai.Part{
				InlineData: &genai.Blob{
					Data:     imageBytes,
					MIMEType: mimeType,
				},
			})
		}

		respStream := session.SendMessageStream(
			ctx,
			parts...,
		)

		respText := ""

		for chunk, err := range respStream {
			if err != nil {
				log.Printf("\nCeva huinea: %v", err)
				continue
			}

			respText += chunk.Text()
			newMsg := tgbotapi.NewEditMessageText(chatID, im.MessageID, respText)
			newMsg.ParseMode = tgbotapi.ModeMarkdown
			_, err = bot.Send(newMsg)
			if err != nil {
				log.Printf("\nCeva huinea: %v", err)
				continue
			}
		}
	}
}
