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

// AI-generated footage (MiniMax video generation). Off by default: it is a
// paid API and each scene takes minutes to generate. The flow is create a
// task, poll it, then download the finished clip. Not covered by automated
// tests against the real service; the request/response handling is tested
// against a mock server.
var (
	minimaxGenURL   = "https://api.minimaxi.com/v1/video_generation"
	minimaxQueryURL = "https://api.minimaxi.com/v1/query/video_generation"
	minimaxFileURL  = "https://api.minimaxi.com/v1/files/retrieve"
)

var (
	aiClient    = &http.Client{Timeout: 60 * time.Second}
	aiPollEvery = 5 * time.Second
)

func aiFootageConfigured(s Settings) bool {
	return s.AIFootage && s.MiniMaxKey != ""
}

func aiPost(key, u string, body []byte, out interface{}) error {
	req, err := http.NewRequest("POST", u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := aiClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("MiniMax: %s %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	return json.Unmarshal(b, out)
}

// minimaxVideo generates one clip for prompt and returns a download URL.
func minimaxVideo(prompt, key, model string) (string, error) {
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("no prompt for the AI footage")
	}
	body, _ := json.Marshal(map[string]interface{}{
		"model":            model,
		"prompt":           prompt,
		"prompt_optimizer": true,
	})
	var task struct {
		TaskID string `json:"task_id"`
	}
	if err := aiPost(key, minimaxGenURL, body, &task); err != nil {
		return "", err
	}
	if task.TaskID == "" {
		return "", errors.New("MiniMax returned no task id")
	}
	deadline := time.Now().Add(8 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(aiPollEvery)
		req, _ := http.NewRequest("GET", minimaxQueryURL+"?task_id="+task.TaskID, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := aiClient.Do(req)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var q struct {
			Status string `json:"status"`
			FileID int64  `json:"file_id"`
		}
		if json.Unmarshal(b, &q) != nil {
			continue
		}
		switch q.Status {
		case "Success":
			if q.FileID == 0 {
				return "", errors.New("MiniMax finished but returned no file")
			}
			req, _ := http.NewRequest("GET", fmt.Sprintf("%s?file_id=%d", minimaxFileURL, q.FileID), nil)
			req.Header.Set("Authorization", "Bearer "+key)
			resp, err := aiClient.Do(req)
			if err != nil {
				return "", err
			}
			fb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			var f struct {
				File struct {
					DownloadURL string `json:"download_url"`
				} `json:"file"`
			}
			if json.Unmarshal(fb, &f) != nil || f.File.DownloadURL == "" {
				return "", errors.New("MiniMax returned no download link")
			}
			return f.File.DownloadURL, nil
		case "Failed":
			return "", errors.New("MiniMax failed to generate the clip")
		}
	}
	return "", errors.New("MiniMax took too long, using stock footage instead")
}
