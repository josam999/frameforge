package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Instagram Reels through the Graph API's resumable upload. There is no
// OAuth connect flow here: the user pastes a long-lived access token and
// their Instagram professional account id (both from the Meta developer
// dashboard). Not covered by tests against the real API; request handling is
// tested against a mock server.
var (
	igGraphURL  = "https://graph.facebook.com/v21.0"
	igPollEvery = 5 * time.Second
)

func igConfigured(s Settings) bool { return s.InstagramToken != "" && s.InstagramUserID != "" }

func igPost(s Settings, path string, fields map[string]string, out interface{}) error {
	form := ""
	sep := "?"
	for k, v := range fields {
		form += sep + k + "=" + urlQueryEscape(v)
		sep = "&"
	}
	req, err := http.NewRequest("POST", igGraphURL+path+form, nil)
	if err != nil {
		return err
	}
	resp, err := uploadClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Instagram: %s %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	return json.Unmarshal(b, out)
}

func urlQueryEscape(v string) string {
	r := strings.NewReplacer("%", "%25", " ", "%20", "&", "%26", "?", "%3F", "#", "%23", "+", "%2B", "=", "%3D")
	return r.Replace(v)
}

// igUpload publishes the rendered video as a Reel and returns its permalink.
func igUpload(s Settings, path, caption string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	// 1) resumable container
	var cont struct {
		ID  string `json:"id"`
		URI string `json:"uri"`
	}
	err = igPost(s, "/"+s.InstagramUserID+"/media", map[string]string{
		"media_type":  "REELS",
		"upload_type": "resumable",
		"caption":     caption,
		"access_token": s.InstagramToken,
	}, &cont)
	if err != nil {
		return "", err
	}
	if cont.ID == "" || cont.URI == "" {
		return "", errors.New("Instagram returned no upload destination")
	}
	// 2) the video bytes
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	req, _ := http.NewRequest("POST", cont.URI, f)
	req.ContentLength = fi.Size()
	req.Header.Set("Authorization", "OAuth "+s.InstagramToken)
	req.Header.Set("Offset", "0")
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := uploadClient.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("Instagram upload failed: %s", resp.Status)
	}
	// 3) wait for processing
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		time.Sleep(igPollEvery)
		req, _ := http.NewRequest("GET", igGraphURL+"/"+cont.ID+"?fields=status_code&access_token="+s.InstagramToken, nil)
		resp, err := uploadClient.Do(req)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var st struct {
			StatusCode string `json:"status_code"`
		}
		if json.Unmarshal(b, &st) != nil {
			continue
		}
		if st.StatusCode == "FINISHED" {
			break
		}
		if st.StatusCode == "ERROR" || st.StatusCode == "EXPIRED" {
			return "", errors.New("Instagram could not process the video")
		}
	}
	// 4) publish
	var pub struct {
		ID string `json:"id"`
	}
	err = igPost(s, "/"+s.InstagramUserID+"/media_publish", map[string]string{
		"creation_id":  cont.ID,
		"access_token": s.InstagramToken,
	}, &pub)
	if err != nil {
		return "", err
	}
	if pub.ID == "" {
		return "", errors.New("Instagram accepted the upload but returned no media id")
	}
	// best-effort permalink
	req, _ = http.NewRequest("GET", igGraphURL+"/"+pub.ID+"?fields=permalink&access_token="+s.InstagramToken, nil)
	if resp, err := uploadClient.Do(req); err == nil {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var pl struct {
			Permalink string `json:"permalink"`
		}
		if json.Unmarshal(b, &pl) == nil && pl.Permalink != "" {
			return pl.Permalink, nil
		}
	}
	return "https://www.instagram.com/", nil
}
