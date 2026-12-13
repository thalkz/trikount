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
	"io"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/thalkz/trikount/models"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// decryptAES128GCM reverses RFC 8291 aes128gcm encryption to verify our sender output.
func decryptAES128GCM(t *testing.T, body []byte, uaPriv *ecdh.PrivateKey, authSecret []byte) []byte {
	t.Helper()
	if len(body) < 86 {
		t.Fatalf("ciphertext too short: %d", len(body))
	}
	salt := body[:16]
	rs := binary.BigEndian.Uint32(body[16:20])
	if rs < 18 {
		t.Fatalf("invalid record size: %d", rs)
	}
	idLen := int(body[20])
	if idLen != 65 {
		t.Fatalf("unexpected keyid length: %d", idLen)
	}
	asPubBytes := body[21 : 21+idLen]
	ciphertext := body[21+idLen:]

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatalf("invalid asPub: %v", err)
	}
	ecdhSecret, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatalf("ecdh failed: %v", err)
	}

	uaPubBytes := uaPriv.PublicKey().Bytes()
	keyInfo := append([]byte("WebPush: info\x00"), uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)

	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		t.Fatalf("hkdf ikm failed: %v", err)
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		t.Fatalf("hkdf extract failed: %v", err)
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		t.Fatalf("hkdf cek failed: %v", err)
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		t.Fatalf("hkdf nonce failed: %v", err)
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		t.Fatalf("aes cipher failed: %v", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatalf("gcm failed: %v", err)
	}
	padded, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("gcm decrypt failed: %v", err)
	}
	if len(padded) == 0 || padded[len(padded)-1] != 0x02 {
		t.Fatalf("missing 0x02 final record delimiter")
	}
	return padded[:len(padded)-1]
}

func TestEncryptPayloadRFC8291Vector(t *testing.T) {
	// Official RFC 8291 Appendix A test vector
	uaPubBytes, _ := base64.RawURLEncoding.DecodeString("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	authSecret, _ := base64.RawURLEncoding.DecodeString("BTBZMqHH6r4Tts7J_aSIgg")
	asPrivBytes, _ := base64.RawURLEncoding.DecodeString("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw")
	salt, _ := base64.RawURLEncoding.DecodeString("DGv6ra1nlYgDCS1FRnbzlw")

	asPriv, err := ecdh.P256().NewPrivateKey(asPrivBytes)
	if err != nil {
		t.Fatalf("failed to parse RFC test private key: %v", err)
	}

	plaintext := []byte("When I grow up, I want to be a watermelon")
	got, err := EncryptPayload(plaintext, uaPubBytes, authSecret, asPriv, salt)
	if err != nil {
		t.Fatalf("EncryptPayload failed: %v", err)
	}

	expectedB64 := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	expected, err := base64.RawURLEncoding.DecodeString(expectedB64)
	if err != nil {
		t.Fatalf("failed to decode expected vector: %v", err)
	}

	if !bytes.Equal(got, expected) {
		t.Fatalf("RFC 8291 Appendix A mismatch:\ngot:  %x\nwant: %x", got, expected)
	}
}

func TestBuildVAPIDHeaderVerification(t *testing.T) {
	pubB64, privB64, err := GenerateVAPIDKeys()
	if err != nil {
		t.Fatalf("GenerateVAPIDKeys failed: %v", err)
	}
	if err := configure(pubB64, privB64, "mailto:test@trikount.com", http.DefaultClient); err != nil {
		t.Fatalf("configure failed: %v", err)
	}

	mu.RLock()
	pubBytes := cfg.pubBytes
	priv := cfg.privateKey
	mu.RUnlock()

	header, err := BuildVAPIDHeader("https://fcm.googleapis.com/fcm/send/abc", "mailto:test@trikount.com", pubBytes, priv, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("BuildVAPIDHeader failed: %v", err)
	}
	if !strings.HasPrefix(header, "vapid t=") || !strings.Contains(header, ", k="+pubB64) {
		t.Fatalf("unexpected VAPID header format: %s", header)
	}

	// Extract JWT and verify ES256 signature
	jwtStr := strings.TrimPrefix(strings.Split(header, ", k=")[0], "vapid t=")
	parts := strings.Split(jwtStr, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT parts, got %d", len(parts))
	}

	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("failed to decode claims: %v", err)
	}
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		t.Fatalf("failed to unmarshal claims: %v", err)
	}
	if claims.Aud != "https://fcm.googleapis.com" || claims.Sub != "mailto:test@trikount.com" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != 64 {
		t.Fatalf("invalid signature bytes: len=%d err=%v", len(sigBytes), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	pubKey := &ecdsa.PublicKey{
		Curve: elliptic.P256(),
		X:     new(big.Int).SetBytes(pubBytes[1:33]),
		Y:     new(big.Int).SetBytes(pubBytes[33:65]),
	}
	r := new(big.Int).SetBytes(sigBytes[:32])
	s := new(big.Int).SetBytes(sigBytes[32:])
	if !ecdsa.Verify(pubKey, digest[:], r, s) {
		t.Fatalf("VAPID JWT signature verification failed")
	}
}

func TestSendEndToEnd(t *testing.T) {
	pubB64, privB64, err := GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}

	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	authSecret := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, authSecret)

	var receivedBody []byte
	var receivedHeaders http.Header
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			receivedHeaders = r.Header.Clone()
			receivedBody, _ = io.ReadAll(r.Body)
			return &http.Response{
				StatusCode: http.StatusCreated,
				Body:       io.NopCloser(strings.NewReader("")),
				Header:     make(http.Header),
			}, nil
		}),
	}

	if err := configure(pubB64, privB64, "mailto:test@trikount.com", mockClient); err != nil {
		t.Fatal(err)
	}

	sub := &models.PushSubscription{
		Endpoint: "https://push.example.com/push/device-1",
		P256dh:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(authSecret),
	}
	want := Payload{
		Title: "Week-end Ski",
		Body:  "Alice a ajouté « Raclette » (42.50€)",
		URL:   "/t/abc123/expenses",
	}

	status, err := Send(context.Background(), sub, want)
	if err != nil || status != http.StatusCreated {
		t.Fatalf("Send failed: status=%d err=%v", status, err)
	}

	if receivedHeaders.Get("Content-Encoding") != "aes128gcm" {
		t.Fatalf("missing Content-Encoding: aes128gcm, got %q", receivedHeaders.Get("Content-Encoding"))
	}
	if !strings.HasPrefix(receivedHeaders.Get("Authorization"), "vapid t=") {
		t.Fatalf("missing VAPID Authorization header, got %q", receivedHeaders.Get("Authorization"))
	}
	if receivedHeaders.Get("TTL") != defaultTTL {
		t.Fatalf("unexpected TTL header: %q", receivedHeaders.Get("TTL"))
	}

	decrypted := decryptAES128GCM(t, receivedBody, uaPriv, authSecret)
	var got Payload
	if err := json.Unmarshal(decrypted, &got); err != nil {
		t.Fatalf("failed to unmarshal decrypted payload: %v", err)
	}
	if got != want {
		t.Fatalf("decrypted payload mismatch: got %+v want %+v", got, want)
	}
}
