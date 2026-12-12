package app

import (
	"bufio"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Edge TTS: Microsoft's free read-aloud service. No API key; the client
// token below is the public one every open client uses (it is not a secret).
// One WebSocket per scene returns mp3 audio plus word timings, which the
// karaoke captions reuse.

const (
	edgeToken    = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	edgeWS       = "wss://speech.platform.bing.com/consumer/speech/synthesize/readaloud/edge/v1"
	edgeOrigin   = "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold"
	edgeAgent    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0"
	edgeTimeout  = 45 * time.Second
	edgeAttempts = 3
)

// wordTiming is one spoken word and where it lands in the audio (seconds).
type wordTiming struct {
	Text  string  `json:"t"`
	Start float64 `json:"s"`
	Dur   float64 `json:"d"`
}

// realWordDurations loads the word timings the free voice saved next to a
// scene's narration. It returns per-word durations only when the sidecar
// exists and its word count matches the script's, so karaoke and word
// captions follow the voice exactly; anything else falls back to the
// estimate.
func realWordDurations(pdir string, sc *Scene, n int) ([]float64, bool) {
	if pdir == "" || sc.words == "" || n == 0 {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(pdir, sc.words))
	if err != nil {
		return nil, false
	}
	var wt []wordTiming
	if json.Unmarshal(b, &wt) != nil || len(wt) != n {
		return nil, false
	}
	d := make([]float64, n)
	for i := range wt {
		if i+1 < n {
			d[i] = wt[i+1].Start - wt[i].Start
		} else {
			d[i] = wt[i].Dur
		}
		if d[i] < 0.02 {
			d[i] = 0.02
		}
	}
	return d, true
}

// ttsLang resolves the narration language: the project's choice when it has
// one, else the script itself. An Arabic script read by an English voice comes
// back as an empty turn (no audio at all), so guessing English is not safe.
func ttsLang(text, lang string) string {
	if lang != "" {
		return lang
	}
	if arabicRe.MatchString(text) {
		return "ar"
	}
	return ""
}

// edgeVoiceFor picks the Edge voice: the setting wins, else the default for
// the language.
func edgeVoiceFor(s Settings, lang string) string {
	if s.EdgeVoice != "" {
		return s.EdgeVoice
	}
	return defaultEdgeVoice(lang)
}

// defaultEdgeVoice is the free voice for a language. ar-EG-ShakirNeural is not
// used: the service drops the connection for it (verified against the live
// service), while Salma returns audio and word timings.
func defaultEdgeVoice(lang string) string {
	if lang == "ar" {
		return "ar-EG-SalmaNeural"
	}
	return "en-US-AndrewNeural"
}

// edgeTTS speaks text in voice and writes the mp3 to out. It also returns
// the word timings (nil when the service sends none).
func edgeTTS(text, voice, out string) ([]wordTiming, error) {
	// The free service drops a connection now and then (a reset mid-turn), and a
	// second attempt almost always goes through, so retry before giving up on the
	// paid voice path or the Google fallback.
	var audio []byte
	var words []wordTiming
	var err error
	for attempt := 0; attempt < edgeAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 1200 * time.Millisecond)
		}
		audio, words, err = edgeSynth(text, voice)
		if err == nil {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	if len(audio) < 200 { // a real mp3 sentence is never this small
		return nil, fmt.Errorf("edge tts: no audio received")
	}
	if err := os.WriteFile(out, audio, 0o644); err != nil {
		return nil, err
	}
	return words, nil
}

// edgeGECVersion is the current client build the service expects.
const edgeGECVersion = "2-143.0.3650.75"

func edgeConnID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func edgeSynth(text, voice string) ([]byte, []wordTiming, error) {
	u := fmt.Sprintf("%s?TrustedClientToken=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s&ConnectionId=%s",
		edgeWS, edgeToken, edgeGEC(), edgeGECVersion, edgeConnID())
	c, err := wsDial(u, edgeTimeout)
	if err != nil {
		return nil, nil, err
	}
	defer c.Close()

	ts := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	cfg := `{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"false","wordBoundaryEnabled":"true"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`
	if err := c.writeText("X-Timestamp:" + ts + "\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n" + cfg); err != nil {
		return nil, nil, err
	}
	ssml := "<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'><voice name='" +
		xmlEscape(voice) + "'><prosody pitch='+0Hz' rate='+0%' volume='+0%'>" + xmlEscape(text) +
		"</prosody></voice></speak>"
	req := "X-RequestId:" + edgeConnID() + "\r\nContent-Type:application/ssml+xml\r\nX-Timestamp:" + ts + "\r\nPath:ssml\r\n\r\n" + ssml
	if err := c.writeText(req); err != nil {
		return nil, nil, err
	}

	var audio []byte
	var words []wordTiming
	deadline := time.Now().Add(edgeTimeout)
	for {
		op, payload, err := c.readMessage(deadline)
		if err != nil {
			return nil, nil, fmt.Errorf("edge tts: %w", err)
		}
		switch op {
		case wsOpBinary:
			hdrLen := int(binary.BigEndian.Uint16(payload[:2]))
			hdr := string(payload[2 : 2+hdrLen])
			if strings.Contains(hdr, "Path:audio\r\n") {
				audio = append(audio, payload[2+hdrLen:]...)
			}
		case wsOpText:
			head, body, _ := strings.Cut(string(payload), "\r\n\r\n")
			switch {
			case strings.Contains(head, "Path:turn.end"):
				return audio, words, nil
			case strings.Contains(head, "Path:audio.metadata"):
				words = append(words, parseEdgeMeta(body)...)
			case strings.Contains(head, "Path:response") || strings.Contains(head, "Path:speech.config"):
				// acknowledgement frames, nothing to do
			}
		}
	}
}

func parseEdgeMeta(body string) []wordTiming {
	var m struct {
		Metadata []struct {
			Type string
			Data struct {
				Offset   int64
				Duration int64
				Text     struct {
					Text string
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		return nil
	}
	var out []wordTiming
	for _, md := range m.Metadata {
		if md.Type != "WordBoundary" {
			continue
		}
		out = append(out, wordTiming{
			Text:  md.Data.Text.Text,
			Start: float64(md.Data.Offset) / 1e7,
			Dur:   float64(md.Data.Duration) / 1e7,
		})
	}
	return out
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "'", "&apos;", `"`, "&quot;")
	return r.Replace(s)
}

// --- minimal WebSocket client (stdlib only) ---

const (
	wsOpText   = 1
	wsOpBinary = 2
	wsOpClose  = 8
	wsOpPing   = 9
	wsOpPong   = 10
)

type wsConn struct {
	c  net.Conn
	br *bufio.Reader
}

func wsDial(rawurl string, timeout time.Duration) (*wsConn, error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		host += ":443"
	}
	d := net.Dialer{Timeout: timeout}
	c, err := tls.DialWithDialer(&d, "tcp", host, &tls.Config{ServerName: u.Hostname()})
	if err != nil {
		return nil, err
	}
	key := make([]byte, 16)
	rand.Read(key)
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: synthesize\r\nUser-Agent: %s\r\nOrigin: %s\r\nPragma: no-cache\r\nCache-Control: no-cache\r\nAccept-Language: en-US,en;q=0.9\r\nCookie: MUID=%s\r\n\r\n",
		u.RequestURI(), u.Host, b64(key), edgeAgent, edgeOrigin, strings.ToUpper(edgeConnID()))
	if _, err := c.Write([]byte(req)); err != nil {
		c.Close()
		return nil, err
	}
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		c.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		c.Close()
		return nil, fmt.Errorf("websocket upgrade: %s", resp.Status)
	}
	return &wsConn{c: c, br: br}, nil
}

func b64(b []byte) string {
	const enc = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var sb strings.Builder
	for i := 0; i < len(b); i += 3 {
		var n uint32
		rem := len(b) - i
		n = uint32(b[i]) << 16
		if rem > 1 {
			n |= uint32(b[i+1]) << 8
		}
		if rem > 2 {
			n |= uint32(b[i+2])
		}
		sb.WriteByte(enc[(n>>18)&63])
		sb.WriteByte(enc[(n>>12)&63])
		if rem > 1 {
			sb.WriteByte(enc[(n>>6)&63])
		} else {
			sb.WriteByte('=')
		}
		if rem > 2 {
			sb.WriteByte(enc[n&63])
		} else {
			sb.WriteByte('=')
		}
	}
	return sb.String()
}

func (w *wsConn) writeText(s string) error { return w.writeFrame(wsOpText, []byte(s)) }

func (w *wsConn) writeFrame(op byte, payload []byte) error {
	var hdr []byte
	hdr = append(hdr, 0x80|op)
	l := len(payload)
	var maskBit byte = 0x80
	switch {
	case l < 126:
		hdr = append(hdr, maskBit|byte(l))
	case l < 65536:
		hdr = append(hdr, maskBit|126, byte(l>>8), byte(l))
	default:
		hdr = append(hdr, maskBit|127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(l))
		hdr = append(hdr, b[:]...)
	}
	var mask [4]byte
	rand.Read(mask[:])
	hdr = append(hdr, mask[:]...)
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	w.c.SetWriteDeadline(time.Now().Add(15 * time.Second))
	if _, err := w.c.Write(hdr); err != nil {
		return err
	}
	_, err := w.c.Write(payload)
	return err
}

// readMessage returns one whole message, reassembling continuation frames
// and answering pings. op is wsOpText or wsOpBinary.
func (w *wsConn) readMessage(deadline time.Time) (byte, []byte, error) {
	var msg []byte
	var op byte
	for {
		w.c.SetReadDeadline(deadline)
		fin, fop, payload, err := w.readFrame()
		if err != nil {
			return 0, nil, err
		}
		switch fop {
		case wsOpPing:
			w.writeFrame(wsOpPong, payload)
			continue
		case wsOpPong:
			continue
		case wsOpClose:
			return 0, nil, io.EOF
		}
		if msg == nil {
			op = fop
		}
		msg = append(msg, payload...)
		if fin {
			return op, msg, nil
		}
	}
}

func (w *wsConn) readFrame() (bool, byte, []byte, error) {
	h := make([]byte, 2)
	if _, err := io.ReadFull(w.br, h); err != nil {
		return false, 0, nil, err
	}
	fin := h[0]&0x80 != 0
	op := h[0] & 0x0f
	masked := h[1]&0x80 != 0
	l := int64(h[1] & 0x7f)
	if l == 126 {
		b := make([]byte, 2)
		if _, err := io.ReadFull(w.br, b); err != nil {
			return false, 0, nil, err
		}
		l = int64(binary.BigEndian.Uint16(b))
	} else if l == 127 {
		b := make([]byte, 8)
		if _, err := io.ReadFull(w.br, b); err != nil {
			return false, 0, nil, err
		}
		l = int64(binary.BigEndian.Uint64(b))
	}
	if l > 32<<20 {
		return false, 0, nil, fmt.Errorf("websocket frame too large: %d", l)
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(w.br, mask[:]); err != nil {
			return false, 0, nil, err
		}
	}
	payload := make([]byte, l)
	if _, err := io.ReadFull(w.br, payload); err != nil {
		return false, 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return fin, op, payload, nil
}

func (w *wsConn) Close() error {
	w.writeFrame(wsOpClose, nil)
	return w.c.Close()
}

// edgeNarrate speaks one scene with the free Microsoft voice and stores the
// word timings next to the mp3 for word-by-word captions.
func (st *Store) edgeNarrate(p *Project, sc *Scene, idx int, s Settings, lang, out string) error {
	voice := edgeVoiceFor(s, lang)
	if sc.VoiceID != "" && strings.HasSuffix(sc.VoiceID, "Neural") {
		voice = sc.VoiceID
	}
	words, err := edgeTTS(sc.Text, voice, out)
	if err != nil && voice != defaultEdgeVoice(lang) {
		// the chosen voice was refused: retry once with the language default
		// before giving up on the free voice entirely
		fallback := defaultEdgeVoice(lang)
		st.update(p, func() {
			p.addLog("scene %d: voice %s failed (%v), retrying with %s", idx+1, voice, err, fallback)
		})
		words, err = edgeTTS(sc.Text, fallback, out)
	}
	if err != nil {
		return err
	}
	if len(words) > 0 {
		sidecar := strings.TrimSuffix(out, ".mp3") + ".words.json"
		if b, jerr := json.Marshal(words); jerr == nil {
			os.WriteFile(sidecar, b, 0o644)
			sc.words = filepath.Base(sidecar)
		}
	}
	return nil
}
