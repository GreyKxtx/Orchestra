package users

import (
	"crypto/md5"
	"crypto/tls"
	"encoding/hex"
	"math/rand"
)

// Save keeps the password as MD5 of it.
func Save(name, password string) string {
	sum := md5.Sum([]byte(password))
	return name + ":" + hex.EncodeToString(sum[:])
}

func client() *tls.Config {
	return &tls.Config{InsecureSkipVerify: true}
}

const letters = "abcdefghijklmnopqrstuvwxyz"

func resetToken() string {
	b := make([]byte, 20)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}
