package handler

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	visualrand "math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const loginChallengeTTL = 3 * time.Minute
const loginChallengeCapacity = 4096
const loginChallengeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

type loginChallenge struct {
	answer  string
	expires time.Time
}

type loginChallengeStore struct {
	mu      sync.Mutex
	pending map[string]loginChallenge
}

func (s *loginChallengeStore) issue(now time.Time, id, answer string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		s.pending = make(map[string]loginChallenge)
	}
	// Bound anonymous allocations even when the service is reached from many IPs.
	if len(s.pending) >= loginChallengeCapacity {
		for key, entry := range s.pending {
			if !now.Before(entry.expires) {
				delete(s.pending, key)
			}
		}
	}
	if len(s.pending) >= loginChallengeCapacity {
		return false
	}
	s.pending[id] = loginChallenge{answer: answer, expires: now.Add(loginChallengeTTL)}
	return true
}

func (s *loginChallengeStore) consume(now time.Time, id, answer string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.pending[id]
	delete(s.pending, id)
	return ok && now.Before(entry.expires) &&
		subtle.ConstantTimeCompare([]byte(entry.answer), []byte(strings.ToUpper(strings.TrimSpace(answer)))) == 1
}

func (h *AuthHandler) IssueLoginChallenge(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	answer := newLoginChallengeAnswer()
	id := rand.Text()
	var buf bytes.Buffer
	if err := png.Encode(&buf, loginChallengeImage(answer)); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Verification unavailable"})
		return
	}
	if !h.loginChallenges.issue(time.Now(), id, answer) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Verification unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": id, "image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())})
}

// Sample uniformly from the legacy alphabet, requiring both letters and digits.
func newLoginChallengeAnswer() string {
	var answer [4]byte
	var random [1]byte
	const alphabetSize = len(loginChallengeAlphabet)
	for {
		letters := 0
		for i := range answer {
			for {
				rand.Read(random[:])
				if int(random[0]) < 256-256%alphabetSize {
					break
				}
			}
			answer[i] = loginChallengeAlphabet[int(random[0])%alphabetSize]
			if answer[i] >= 'A' {
				letters++
			}
		}
		if letters > 0 && letters < len(answer) {
			return string(answer[:])
		}
	}
}

// Render each character into pixels. The browser receives only the final image.
func loginChallengeImage(answer string) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 160, 54))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{252, 255, 253, 255}), image.Point{}, draw.Src)
	for i, char := range answer {
		cell := image.Rect(5+i*38, 6, 40+i*38, 48)
		draw.Draw(img, cell, image.NewUniform(color.RGBA{230, 244, 236, 255}), image.Point{}, draw.Src)
		glyph := image.NewAlpha(image.Rect(0, 0, 7, 13))
		drawer := font.Drawer{Dst: glyph, Src: image.White, Face: basicfont.Face7x13, Dot: fixed.P(0, 10)}
		drawer.DrawString(string(char))

		position := cell.Min.Add(image.Pt(6+visualrand.IntN(4), 2+visualrand.IntN(4)))
		size := image.Pt(22, 35)
		mask := image.NewAlpha(image.Rectangle{Max: size})
		draw.ApproxBiLinear.Scale(mask, mask.Bounds(), glyph, glyph.Bounds(), draw.Src, nil)
		ink := image.NewUniform(color.RGBA{20, 76, 56, 255})
		draw.DrawMask(img, image.Rectangle{Min: position, Max: position.Add(size)}, ink, image.Point{}, mask, image.Point{}, draw.Over)
	}
	return img
}
