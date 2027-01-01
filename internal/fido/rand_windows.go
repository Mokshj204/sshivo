package fido

import "crypto/rand"

func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("fido: no randomness: " + err.Error())
	}
	return b
}
