package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAI-compatible script provider: one setting covers OpenAI, DeepSeek,
// OpenRouter, Groq, Ollama and any other service that speaks
// /chat/completions. Off by default; the base URL is the user's own choice,
// so unlike pasted links it is allowed to point at localhost (Ollama).
func openAIConfigured(s Settings) bool {
	return s.OpenAICompat && s.OpenAIBaseURL != "" && s.OpenAIModel != ""
}

var openAIClient = &http.Client{Timeout: 90 * time.Second}

// openAIText asks an OpenAI-compatible chat endpoint for plain text.
func openAIText(s Settings, prompt string) (string, error) {
	body, _ := json.Marshal(map[string]interface{}{
		"model":    s.OpenAIModel,
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	})
	req, err := http.NewRequest("POST", s.OpenAIBaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.OpenAIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.OpenAIKey)
	}
	resp, err := openAIClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("script provider unreachable: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return "", fmt.Errorf("script provider: %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var gr struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&gr); err != nil || len(gr.Choices) == 0 {
		return "", errors.New("script provider returned no text")
	}
	return strings.TrimSpace(gr.Choices[0].Message.Content), nil
}
