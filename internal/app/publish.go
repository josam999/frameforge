package app

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Direct upload to YouTube and TikTok. Nothing here works until the user adds
// an OAuth client in Settings and connects the account once. Tokens are kept
// in settings.json (0600) and never returned by the API.

var (
	ytAuthURL    = "https://accounts.google.com/o/oauth2/v2/auth"
	ytTokenURL   = "https://oauth2.googleapis.com/token"
	ytUploadURL  = "https://www.googleapis.com/upload/youtube/v3/videos"
	ttAuthURL    = "https://www.tiktok.com/v2/auth/authorize/"
	ttTokenURL   = "https://open.tiktokapis.com/v2/oauth/token/"
	ttInitURL    = "https://open.tiktokapis.com/v2/post/publish/inbox/video/init/"
	uploadClient = &http.Client{Timeout: 30 * time.Minute}
)

var (
	oauthMu     sync.Mutex
	oauthStates = map[string]string{} // state -> provider
)

func newState(provider string) string {
	b := make([]byte, 16)
	rand.Read(b)
	s := hex.EncodeToString(b)
	oauthMu.Lock()
	oauthStates[s] = provider
	oauthMu.Unlock()
	return s
}

func takeState(s, provider string) bool {
	oauthMu.Lock()
	defer oauthMu.Unlock()
	if oauthStates[s] != provider || s == "" {
		return false
	}
	delete(oauthStates, s)
	return true
}

func redirectURI(r *http.Request, provider string) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/api/publish/" + provider + "/callback"
}

func ytConfigured(s Settings) bool { return s.YouTubeClientID != "" && s.YouTubeClientSecret != "" }
func ytConnected(s Settings) bool  { return ytConfigured(s) && s.YouTubeRefreshToken != "" }
func ttConfigured(s Settings) bool { return s.TikTokClientKey != "" && s.TikTokClientSecret != "" }
func ttConnected(s Settings) bool  { return ttConfigured(s) && s.TikTokRefreshToken != "" }

func postForm(u string, form url.Values, out interface{}) error {
	req, err := http.NewRequest("POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := uploadClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	return json.Unmarshal(b, out)
}

type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
}

// ---- YouTube ----

func ytExchange(s Settings, code, redirect string) (string, error) {
	var t tokenReply
	err := postForm(ytTokenURL, url.Values{
		"code": {code}, "client_id": {s.YouTubeClientID}, "client_secret": {s.YouTubeClientSecret},
		"redirect_uri": {redirect}, "grant_type": {"authorization_code"},
	}, &t)
	if err != nil {
		return "", err
	}
	if t.RefreshToken == "" {
		return "", errors.New("Google did not return a refresh token: remove the app from your Google account permissions and connect again")
	}
	return t.RefreshToken, nil
}

func ytAccessToken(s Settings) (string, error) {
	var t tokenReply
	err := postForm(ytTokenURL, url.Values{
		"client_id": {s.YouTubeClientID}, "client_secret": {s.YouTubeClientSecret},
		"refresh_token": {s.YouTubeRefreshToken}, "grant_type": {"refresh_token"},
	}, &t)
	if err != nil {
		return "", fmt.Errorf("YouTube sign-in failed: %w", err)
	}
	return t.AccessToken, nil
}

type publishRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Privacy     string `json:"privacy"` // private | unlisted | public
}

// ytUpload sends the file with the resumable upload protocol (one request).
func ytUpload(s Settings, path string, pr publishRequest) (string, error) {
	tok, err := ytAccessToken(s)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, _ := f.Stat()
	privacy := pr.Privacy
	if privacy != "public" && privacy != "unlisted" {
		privacy = "private" // safe default
	}
	meta, _ := json.Marshal(map[string]interface{}{
		"snippet": map[string]string{"title": pr.Title, "description": pr.Description},
		"status":  map[string]interface{}{"privacyStatus": privacy, "selfDeclaredMadeForKids": false},
	})
	req, _ := http.NewRequest("POST", ytUploadURL+"?uploadType=resumable&part=snippet,status", bytes.NewReader(meta))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("X-Upload-Content-Type", "video/mp4")
	req.Header.Set("X-Upload-Content-Length", fmt.Sprint(fi.Size()))
	resp, err := uploadClient.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusOK || loc == "" {
		return "", fmt.Errorf("YouTube refused the upload: %s", resp.Status)
	}
	put, _ := http.NewRequest("PUT", loc, f)
	put.ContentLength = fi.Size()
	put.Header.Set("Content-Type", "video/mp4")
	resp, err = uploadClient.Do(put)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("YouTube upload failed: %s %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	var v struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(b, &v) != nil || v.ID == "" {
		return "", errors.New("YouTube accepted the file but returned no video id")
	}
	return "https://youtu.be/" + v.ID, nil
}

// ---- TikTok ----

func ttExchange(s Settings, code, redirect string) (string, error) {
	var t tokenReply
	err := postForm(ttTokenURL, url.Values{
		"client_key": {s.TikTokClientKey}, "client_secret": {s.TikTokClientSecret},
		"code": {code}, "grant_type": {"authorization_code"}, "redirect_uri": {redirect},
	}, &t)
	if err != nil {
		return "", err
	}
	if t.RefreshToken == "" {
		return "", errors.New("TikTok did not return a refresh token")
	}
	return t.RefreshToken, nil
}

// ttUpload sends the video to the user's TikTok inbox as a draft (the
// video.upload scope). The user finishes and posts it inside the TikTok app.
func ttUpload(s Settings, path string) error {
	var t tokenReply
	if err := postForm(ttTokenURL, url.Values{
		"client_key": {s.TikTokClientKey}, "client_secret": {s.TikTokClientSecret},
		"refresh_token": {s.TikTokRefreshToken}, "grant_type": {"refresh_token"},
	}, &t); err != nil {
		return fmt.Errorf("TikTok sign-in failed: %w", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Size() > 64<<20 {
		return errors.New("the video is over 64 MB: use a lower quality profile for TikTok")
	}
	body, _ := json.Marshal(map[string]interface{}{"source_info": map[string]interface{}{
		"source": "FILE_UPLOAD", "video_size": fi.Size(), "chunk_size": fi.Size(), "total_chunk_count": 1,
	}})
	req, _ := http.NewRequest("POST", ttInitURL, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+t.AccessToken)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	resp, err := uploadClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var init struct {
		Data struct {
			UploadURL string `json:"upload_url"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &init) != nil || init.Data.UploadURL == "" {
		return fmt.Errorf("TikTok refused the upload: %s %s", resp.Status, strings.TrimSpace(string(b[:min(len(b), 300)])))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	put, _ := http.NewRequest("PUT", init.Data.UploadURL, f)
	put.ContentLength = fi.Size()
	put.Header.Set("Content-Type", "video/mp4")
	put.Header.Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", fi.Size()-1, fi.Size()))
	r2, err := uploadClient.Do(put)
	if err != nil {
		return err
	}
	defer r2.Body.Close()
	if r2.StatusCode >= 300 {
		return fmt.Errorf("TikTok upload failed: %s", r2.Status)
	}
	return nil
}

func registerPublishRoutes(mux *http.ServeMux, st *Store) {
	snap := func() Settings {
		st.mu.Lock()
		defer st.mu.Unlock()
		return st.Settings
	}
	mux.HandleFunc("GET /api/publish/status", func(w http.ResponseWriter, r *http.Request) {
		s := snap()
		writeJSON(w, map[string]interface{}{
			"youtube":   map[string]interface{}{"configured": ytConfigured(s), "connected": ytConnected(s), "redirect_uri": redirectURI(r, "youtube")},
			"tiktok":    map[string]interface{}{"configured": ttConfigured(s), "connected": ttConnected(s), "redirect_uri": redirectURI(r, "tiktok")},
			"instagram": map[string]interface{}{"configured": igConfigured(s), "connected": igConfigured(s)},
		})
	})
	mux.HandleFunc("GET /api/publish/{provider}/auth", func(w http.ResponseWriter, r *http.Request) {
		s := snap()
		switch p := r.PathValue("provider"); p {
		case "youtube":
			if !ytConfigured(s) {
				http.Error(w, "ضيف YouTube Client ID و Secret في الإعدادات الأول", 400)
				return
			}
			q := url.Values{"client_id": {s.YouTubeClientID}, "redirect_uri": {redirectURI(r, p)},
				"response_type": {"code"}, "scope": {"https://www.googleapis.com/auth/youtube.upload"},
				"access_type": {"offline"}, "prompt": {"consent"}, "state": {newState(p)}}
			http.Redirect(w, r, ytAuthURL+"?"+q.Encode(), http.StatusFound)
		case "tiktok":
			if !ttConfigured(s) {
				http.Error(w, "ضيف TikTok Client Key و Secret في الإعدادات الأول", 400)
				return
			}
			q := url.Values{"client_key": {s.TikTokClientKey}, "redirect_uri": {redirectURI(r, p)},
				"response_type": {"code"}, "scope": {"video.upload"}, "state": {newState(p)}}
			http.Redirect(w, r, ttAuthURL+"?"+q.Encode(), http.StatusFound)
		default:
			http.Error(w, "خدمة مش معروفة: حدّث الصفحة وجرب تاني", 404)
		}
	})
	mux.HandleFunc("GET /api/publish/{provider}/callback", func(w http.ResponseWriter, r *http.Request) {
		p := r.PathValue("provider")
		if p != "youtube" && p != "tiktok" {
			http.Error(w, "خدمة مش معروفة: حدّث الصفحة وجرب تاني", 404)
			return
		}
		if !takeState(r.URL.Query().Get("state"), p) {
			http.Error(w, "الربط مش صالح أو انتهت صلاحيته: ابدأ تاني من الإعدادات", 400)
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "الربط اتلغى: جرب تربط تاني من الإعدادات", 400)
			return
		}
		s := snap()
		var tok string
		var err error
		if p == "youtube" {
			tok, err = ytExchange(s, code, redirectURI(r, p))
		} else {
			tok, err = ttExchange(s, code, redirectURI(r, p))
		}
		if err != nil {
			http.Error(w, err.Error(), 502)
			return
		}
		st.mu.Lock()
		if p == "youtube" {
			st.Settings.YouTubeRefreshToken = tok
		} else {
			st.Settings.TikTokRefreshToken = tok
		}
		err = saveSettings(st.dir, st.Settings)
		st.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		http.Redirect(w, r, "/#settings", http.StatusFound)
	})
	mux.HandleFunc("POST /api/projects/{id}/publish/{provider}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := st.lookup(r.PathValue("id"))
		if !ok {
			http.Error(w, "مش موجود: يمكن اتمسح. ارجع للصفحة الرئيسية واختار المشروع من القايمة", 404)
			return
		}
		st.mu.Lock()
		status, output := p.Status, p.Output
		title := p.Title
		st.mu.Unlock()
		if status != "done" || output == "" {
			http.Error(w, "اعمل الفيديو الأول", 400)
			return
		}
		var pr publishRequest
		decode(r, &pr)
		if strings.TrimSpace(pr.Title) == "" {
			pr.Title = title
		}
		file := filepath.Join(p.dir, filepath.Base(output))
		s := snap()
		switch prov := r.PathValue("provider"); prov {
		case "youtube":
			if !ytConnected(s) {
				http.Error(w, "YouTube مش مربوط: ضيف الـ Client ID والـ Secret في الإعدادات ودوس ربط", 400)
				return
			}
			link, err := ytUpload(s, file, pr)
			if err != nil {
				st.update(p, func() { p.addLog("YouTube upload failed: %v", err) })
				http.Error(w, err.Error(), 502)
				return
			}
			st.update(p, func() { p.addLog("uploaded to YouTube: %s", link) })
			writeJSON(w, map[string]string{"status": "ok", "url": link})
		case "tiktok":
			if !ttConnected(s) {
				http.Error(w, "تيك توك مش مربوط: ضيف الـ Client Key والـ Secret في الإعدادات ودوس ربط", 400)
				return
			}
			if err := ttUpload(s, file); err != nil {
				st.update(p, func() { p.addLog("TikTok upload failed: %v", err) })
				http.Error(w, err.Error(), 502)
				return
			}
			st.update(p, func() { p.addLog("sent to the TikTok inbox as a draft") })
			writeJSON(w, map[string]string{"status": "ok", "note": "افتح تطبيق تيك توك وكمّل النشر من المسودات"})
		case "instagram":
			if !igConfigured(s) {
				http.Error(w, "إنستجرام مش مضبوط: ضيف الـ Access Token والـ Account ID في الإعدادات", 400)
				return
			}
			caption := pr.Title
			if pr.Description != "" {
				caption = pr.Title + "\n\n" + pr.Description
			}
			link, err := igUpload(s, file, caption)
			if err != nil {
				st.update(p, func() { p.addLog("Instagram upload failed: %v", err) })
				http.Error(w, err.Error(), 502)
				return
			}
			st.update(p, func() { p.addLog("published to Instagram: %s", link) })
			writeJSON(w, map[string]string{"status": "ok", "url": link})
		default:
			http.Error(w, "خدمة مش معروفة: حدّث الصفحة وجرب تاني", 404)
		}
	})
}
