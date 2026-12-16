package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
)

var errRejected = errors.New("telegram declined request")

func (b *Bot) send(ctx context.Context, id int64, text string, keys [][]button) error {
	payload := map[string]any{"chat_id": id, "text": text}
	if len(keys) > 0 {
		payload["reply_markup"] = keyboard{keys}
	}
	return b.call(ctx, "sendMessage", payload)
}

func (b *Bot) call(ctx context.Context, method string, payload map[string]any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode telegram request: %w", err)
	}
	return b.post(ctx, method, "application/json", bytes.NewReader(data))
}

func (b *Bot) photo(ctx context.Context, id, messageID int64, caption string, keys [][]button, png []byte) error {
	markup, err := json.Marshal(keyboard{keys})
	if err != nil {
		return fmt.Errorf("encode keyboard: %w", err)
	}
	fields := map[string]string{"chat_id": strconv.FormatInt(id, 10), "reply_markup": string(markup)}
	method := "sendPhoto"
	if messageID == 0 {
		fields["caption"] = caption
	} else {
		method = "editMessageMedia"
		media, err := json.Marshal(map[string]string{"type": "photo", "media": "attach://photo", "caption": caption})
		if err != nil {
			return fmt.Errorf("encode photo: %w", err)
		}
		fields["media"] = string(media)
		fields["message_id"] = strconv.FormatInt(messageID, 10)
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			return fmt.Errorf("write telegram field: %w", err)
		}
	}
	file, err := writer.CreateFormFile("photo", "report.png")
	if err != nil {
		return fmt.Errorf("create attachment: %w", err)
	}
	if _, err = file.Write(png); err != nil {
		return fmt.Errorf("attach report: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("finish multipart: %w", err)
	}
	return b.post(ctx, method, writer.FormDataContentType(), &buf)
}

func (b *Bot) post(ctx context.Context, method, contentType string, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.base+method, body)
	if err != nil {
		return errors.New("invalid telegram endpoint")
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := b.client.Do(req)
	if err != nil {
		return errors.New("telegram unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	var result struct {
		OK          bool
		Description string
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return fmt.Errorf("decode telegram response: %w", err)
	}
	if (method == "editMessageMedia" || method == "editMessageText" || method == "editMessageWidgetData") && resp.StatusCode == 400 && strings.Contains(result.Description, "message is not modified") {
		return nil
	}
	if resp.StatusCode == 400 || resp.StatusCode == 403 || resp.StatusCode == 404 {
		return fmt.Errorf("%w: %s HTTP %d", errRejected, method, resp.StatusCode)
	}
	if !result.OK || resp.StatusCode != 200 {
		return fmt.Errorf("telegram %s: HTTP %d", method, resp.StatusCode)
	}
	return nil
}
