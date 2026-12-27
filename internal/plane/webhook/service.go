package webhook

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

const (
	// secretVersion prefixes values encrypted with a derived key. Base64 has no
	// colon, so older values cannot carry it.
	secretVersion = "v2:"
	secretContext = "tidefly webhook secret v2"
	keyLen        = 32
)

// Service encrypts webhook signing secrets with AES-256-GCM.
type Service struct {
	appSecret string
}

// NewService returns a Service for the application secret.
func NewService(appSecret string) *Service {
	return &Service{appSecret: appSecret}
}

// EncryptSecret encrypts a signing secret for storage.
func (s *Service) EncryptSecret(plaintext string) (string, error) {
	gcm, err := s.cipher()
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return secretVersion + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptSecret decrypts a stored signing secret.
func (s *Service) DecryptSecret(encrypted string) (string, error) {
	value, ok := strings.CutPrefix(encrypted, secretVersion)
	if !ok {
		return "", fmt.Errorf("unknown secret format")
	}
	gcm, err := s.cipher()
	if err != nil {
		return "", err
	}
	return open(gcm, value)
}

func (s *Service) cipher() (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, []byte(s.appSecret), nil, secretContext, keyLen)
	if err != nil {
		return nil, fmt.Errorf("derive key: %w", err)
	}
	return newGCM(key)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

func open(gcm cipher.AEAD, encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("decode: %w", err)
	}
	if len(data) < gcm.NonceSize() {
		return "", fmt.Errorf("ciphertext too short")
	}
	plaintext, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt: %w", err)
	}
	return string(plaintext), nil
}
