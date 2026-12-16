package crypt

import (
	"crypto/hmac"
	"crypto/sha256"
	"hash"
)

func GetSign(key string, data []byte) ([]byte, error) {
	h := hmac.New(sha256.New, []byte(key))
	_, err := h.Write(data)
	if err != nil {
		return nil, err
	}

	return h.Sum(nil), nil
}

func CheckSign(key string, data, sign []byte) (bool, error) {
	calculated, err := GetSign(key, data)
	if err != nil {
		return false, err
	}

	return hmac.Equal(calculated, sign), nil
}

type Hash struct {
	hash.Hash
}

func NewHash(key string) *Hash {
	return &Hash{
		hmac.New(sha256.New, []byte(key)),
	}
}
