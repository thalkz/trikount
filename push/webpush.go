package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/thalkz/trikount/database"
	"github.com/thalkz/trikount/format"
	"github.com/thalkz/trikount/models"
)

const (
	defaultVAPIDSubject = "mailto:contact@trikount.com"
	defaultRecordSize   = 4096
	defaultTTL          = "86400"
	pushSendTimeout     = 10 * time.Second
)

type Payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
}

type config struct {
	publicKey  string
	pubBytes   []byte
	privateKey *ecdsa.PrivateKey
	subject    string
	httpClient *http.Client
}

var (
	mu  sync.RWMutex
	cfg *config
)

// Init loads VAPID keys from environment variables (VAPID_PUBLIC_KEY / VAPID_PRIVATE_KEY),
// or falls back to persistent keys stored in SQLite (auto-generating them on first run).
func Init() error {
	subject := strings.TrimSpace(os.Getenv("VAPID_SUBJECT"))
	if subject == "" {
		subject = defaultVAPIDSubject
	}

	pubKey := strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY"))
	privKey := strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY"))

	if pubKey == "" || privKey == "" {
		var err error
		pubKey, err = database.GetConfig("vapid_public_key")
		if err != nil {
			return fmt.Errorf("failed to load vapid public key: %w", err)
		}
		privKey, err = database.GetConfig("vapid_private_key")
		if err != nil {
			return fmt.Errorf("failed to load vapid private key: %w", err)
		}
	}

	if pubKey == "" || privKey == "" {
		var err error
		pubKey, privKey, err = GenerateVAPIDKeys()
		if err != nil {
			return fmt.Errorf("failed to generate vapid keys: %w", err)
		}
		if err := database.SetConfig("vapid_public_key", pubKey); err != nil {
			return fmt.Errorf("failed to store vapid public key: %w", err)
		}
		if err := database.SetConfig("vapid_private_key", privKey); err != nil {
			return fmt.Errorf("failed to store vapid private key: %w", err)
		}
		log.Printf("INFO: Generated and saved new VAPID keypair for Web Push")
	}

	return configure(pubKey, privKey, subject, &http.Client{Timeout: pushSendTimeout})
}

func configure(pubKeyB64, privKeyB64, subject string, client *http.Client) error {
	pubBytes, err := decodeBase64URL(pubKeyB64)
	if err != nil {
		return fmt.Errorf("invalid vapid public key: %w", err)
	}
	if len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return fmt.Errorf("invalid vapid public key length: got %d, want 65 uncompressed bytes", len(pubBytes))
	}

	privBytes, err := decodeBase64URL(privKeyB64)
	if err != nil {
		return fmt.Errorf("invalid vapid private key: %w", err)
	}
	ecdhPriv, err := ecdh.P256().NewPrivateKey(privBytes)
	if err != nil {
		return fmt.Errorf("invalid vapid private key scalar: %w", err)
	}

	derivedPub := ecdhPriv.PublicKey().Bytes()
	if !bytes.Equal(derivedPub, pubBytes) {
		return fmt.Errorf("vapid public key does not match private key")
	}

	ecdsaPriv := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(derivedPub[1:33]),
			Y:     new(big.Int).SetBytes(derivedPub[33:65]),
		},
		D: new(big.Int).SetBytes(privBytes),
	}

	mu.Lock()
	cfg = &config{
		publicKey:  base64.RawURLEncoding.EncodeToString(pubBytes),
		pubBytes:   pubBytes,
		privateKey: ecdsaPriv,
		subject:    subject,
		httpClient: client,
	}
	mu.Unlock()
	return nil
}

// PublicKey returns the active base64url-encoded VAPID public key, or "" if not initialized.
func PublicKey() string {
	mu.RLock()
	defer mu.RUnlock()
	if cfg == nil {
		return ""
	}
	return cfg.publicKey
}

// GenerateVAPIDKeys generates a new P-256 keypair encoded as raw base64url strings.
func GenerateVAPIDKeys() (publicKey string, privateKey string, err error) {
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("failed to generate p256 key: %w", err)
	}
	pubB64 := base64.RawURLEncoding.EncodeToString(priv.PublicKey().Bytes())
	privB64 := base64.RawURLEncoding.EncodeToString(priv.Bytes())
	return pubB64, privB64, nil
}

// ValidateSubscription checks that a client push subscription payload is well-formed.
func ValidateSubscription(endpoint, p256dh, auth string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("invalid push endpoint URL")
	}
	pubBytes, err := decodeBase64URL(p256dh)
	if err != nil || len(pubBytes) != 65 {
		return fmt.Errorf("invalid p256dh key")
	}
	if _, err := ecdh.P256().NewPublicKey(pubBytes); err != nil {
		return fmt.Errorf("invalid p256dh curve point: %w", err)
	}
	authBytes, err := decodeBase64URL(auth)
	if err != nil || len(authBytes) != 16 {
		return fmt.Errorf("invalid auth secret")
	}
	return nil
}

// Send encrypts payload per RFC 8291 (aes128gcm) and delivers it with VAPID (RFC 8292).
func Send(ctx context.Context, sub *models.PushSubscription, payload Payload) (int, error) {
	mu.RLock()
	c := cfg
	mu.RUnlock()
	if c == nil {
		return 0, fmt.Errorf("push sender is not initialized")
	}

	uaPubBytes, err := decodeBase64URL(sub.P256dh)
	if err != nil {
		return 0, fmt.Errorf("failed to decode p256dh: %w", err)
	}
	authBytes, err := decodeBase64URL(sub.Auth)
	if err != nil {
		return 0, fmt.Errorf("failed to decode auth secret: %w", err)
	}

	plaintext, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal push payload: %w", err)
	}

	body, err := EncryptPayload(plaintext, uaPubBytes, authBytes, nil, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to encrypt push payload: %w", err)
	}

	authHeader, err := BuildVAPIDHeader(sub.Endpoint, c.subject, c.pubBytes, c.privateKey, time.Now().Add(12*time.Hour))
	if err != nil {
		return 0, fmt.Errorf("failed to build vapid header: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("failed to build push request: %w", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", defaultTTL)
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", authHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("push HTTP request failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("push service returned status %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// NotifyNewExpense sends push notifications asynchronously to all subscribers of a project.
// If excludeMemberId > 0, devices subscribed as that member are skipped.
func NotifyNewExpense(projectId, projectName, title string, amount float64, paidByName string, isTransfer bool, excludeMemberId int) {
	if PublicKey() == "" {
		return
	}

	var body string
	if isTransfer {
		body = fmt.Sprintf("%s a ajouté un remboursement de %s", paidByName, format.ToEuro(amount))
	} else {
		body = fmt.Sprintf("%s a ajouté « %s » (%s)", paidByName, title, format.ToEuro(amount))
	}

	payload := Payload{
		Title: projectName,
		Body:  body,
		URL:   fmt.Sprintf("/t/%s/expenses", projectId),
	}

	go func() {
		subs, err := database.GetPushSubscriptions(projectId)
		if err != nil {
			log.Printf("WARN: failed to load push subscriptions for project %s: %v", projectId, err)
			return
		}
		if len(subs) == 0 {
			return
		}

		var wg sync.WaitGroup
		for _, sub := range subs {
			if excludeMemberId > 0 && sub.MemberId == excludeMemberId {
				continue
			}
			wg.Add(1)
			go func(s *models.PushSubscription) {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), pushSendTimeout)
				defer cancel()

				status, err := Send(ctx, s, payload)
				if err != nil {
					if status == http.StatusNotFound || status == http.StatusGone {
						if delErr := database.DeletePushSubscriptionByEndpoint(s.Endpoint); delErr != nil {
							log.Printf("WARN: failed to delete expired subscription: %v", delErr)
						}
						return
					}
					log.Printf("WARN: failed to send push notification to %s: %v", s.Endpoint, err)
				}
			}(sub)
		}
		wg.Wait()
	}()
}

// EncryptPayload encrypts plaintext according to RFC 8291 ("aes128gcm" content coding).
// If asPriv or salt are nil, cryptographically random values are generated.
func EncryptPayload(plaintext, uaPubBytes, authSecret []byte, asPriv *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid ua public key: %w", err)
	}

	if asPriv == nil {
		asPriv, err = ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			return nil, fmt.Errorf("failed to generate ephemeral key: %w", err)
		}
	}
	asPubBytes := asPriv.PublicKey().Bytes()

	if salt == nil {
		salt = make([]byte, 16)
		if _, err := io.ReadFull(rand.Reader, salt); err != nil {
			return nil, fmt.Errorf("failed to generate salt: %w", err)
		}
	} else if len(salt) != 16 {
		return nil, fmt.Errorf("salt must be 16 bytes, got %d", len(salt))
	}

	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh key agreement failed: %w", err)
	}

	// RFC 8291 Section 3.3: IKM = HKDF(salt=auth_secret, ikm=ecdh_secret, info="WebPush: info\x00" || ua_public || as_public, L=32)
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)

	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, fmt.Errorf("failed to derive ikm: %w", err)
	}

	// RFC 8188 Section 2.2-2.3: PRK = HKDF-Extract(salt, IKM)
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, fmt.Errorf("failed to extract prk: %w", err)
	}

	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, fmt.Errorf("failed to derive cek: %w", err)
	}

	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, fmt.Errorf("failed to derive nonce: %w", err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, fmt.Errorf("failed to create aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create gcm: %w", err)
	}

	// Single final record: plaintext || 0x02 delimiter
	padded := make([]byte, len(plaintext)+1)
	copy(padded, plaintext)
	padded[len(plaintext)] = 0x02

	ciphertext := gcm.Seal(nil, nonce, padded, nil)

	rs := uint32(defaultRecordSize)
	if minRS := uint32(len(ciphertext) + 1); minRS > rs {
		rs = minRS
	}

	// RFC 8188 Section 2.1 header: salt (16) || rs (4) || idlen (1) || keyid (65) || ciphertext
	out := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	out = append(out, salt...)
	var rsBuf [4]byte
	binary.BigEndian.PutUint32(rsBuf[:], rs)
	out = append(out, rsBuf[:]...)
	out = append(out, byte(len(asPubBytes)))
	out = append(out, asPubBytes...)
	out = append(out, ciphertext...)
	return out, nil
}

// BuildVAPIDHeader builds an RFC 8292 Authorization header ("vapid t=<jwt>, k=<pub>").
func BuildVAPIDHeader(endpoint, subject string, pubBytes []byte, priv *ecdsa.PrivateKey, exp time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid endpoint URL")
	}
	aud := u.Scheme + "://" + u.Host

	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsJSON, err := json.Marshal(struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}{
		Aud: aud,
		Exp: exp.Unix(),
		Sub: subject,
	})
	if err != nil {
		return "", fmt.Errorf("failed to marshal vapid claims: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)

	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return "", fmt.Errorf("failed to sign vapid jwt: %w", err)
	}

	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])

	jwt := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	pubB64 := base64.RawURLEncoding.EncodeToString(pubBytes)
	return fmt.Sprintf("vapid t=%s, k=%s", jwt, pubB64), nil
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	return base64.RawURLEncoding.DecodeString(s)
}
