package secretstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
)

const documentPrefix = "document/"

// DocumentSecrets encrypts document credentials before they reach the secret database.
type DocumentSecrets struct {
	store *Store
	key   []byte
	aead  cipher.AEAD
}

func NewDocumentSecrets(store *Store, encodedKey string) (*DocumentSecrets, error) {
	key, err := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || len(key) != 32 || store == nil {
		return nil, errors.New("document secret storage requires a secret database and a base64-encoded 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &DocumentSecrets{store: store, key: key, aead: aead}, nil
}

func (s *DocumentSecrets) Seal(scope string, raw []byte) (string, error) {
	if scope == "" || len(raw) == 0 {
		return "", errors.New("invalid document secret")
	}
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte("cored/document-secret/v1\x00" + scope + "\x00"))
	_, _ = mac.Write(raw)
	name := documentPrefix + hex.EncodeToString(mac.Sum(nil))
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := s.aead.Seal(nonce, nonce, raw, []byte(scope+"\x00"+name))
	if err := s.store.set(name, base64.StdEncoding.EncodeToString(sealed)); err != nil {
		return "", errors.New("could not save a document secret")
	}
	return "secret:" + name, nil
}

// Resolve decrypts an explicit reference after the caller authorizes the scope.
func (s *DocumentSecrets) Resolve(ref, scope string, allowed bool) (string, error) {
	name, ok := strings.CutPrefix(ref, "secret:"+documentPrefix)
	if !allowed || !ok || scope == "" || len(name) != 64 {
		return "", ErrNotFound
	}
	name = documentPrefix + name
	value, err := s.store.Secret(name)
	if err != nil {
		return "", ErrNotFound
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return "", ErrNotFound
	}
	plain, err := s.aead.Open(nil, raw[:s.aead.NonceSize()], raw[s.aead.NonceSize():], []byte(scope+"\x00"+name))
	if err != nil {
		return "", ErrNotFound
	}
	return string(plain), nil
}
