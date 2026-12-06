package secrets

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"math/big"
	"strconv"
	"strings"
)

// Wallet keys (BV-343). Three shapes, each checked on its own value only,
// with no file of a wallet opened and nothing sent anywhere:
//   - a Bitcoin private key in WIF: base58check, version 0x80, 32 bytes of
//     key (and 0x01 when compressed), its 4-byte checksum verified;
//   - a 64-character hex key, only when the variable's name says it is a
//     wallet key (PRIVATE_KEY, *_PRIVATE_KEY, WALLET_KEY, MNEMONIC,
//     SEED_PHRASE, SEED): without the name, that shape is any SHA-256;
//   - a BIP-39 recovery phrase of 12, 15, 18, 21 or 24 words of the English
//     list, its checksum verified, only in a variable named MNEMONIC,
//     SEED_PHRASE or SEED. A phrase written anywhere else is not looked for:
//     twelve words of the list read like ordinary text.
//
// The English word list is bitcoin/bips bip-0039/english.txt, embedded as it
// is (SHA-256 2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda,
// checked by a test).

//go:embed bip39_english.txt
var bip39English string

// bip39Index maps each word of the English list to its index (0 to 2047).
var bip39Index = func() map[string]int {
	words := strings.Fields(bip39English)
	m := make(map[string]int, len(words))
	for i, w := range words {
		m[w] = i
	}
	return m
}()

// bip39Lengths are the word counts a BIP-39 phrase can have.
var bip39Lengths = map[int]bool{12: true, 15: true, 18: true, 21: true, 24: true}

// validMnemonic reports whether phrase is a BIP-39 phrase of the English
// list whose checksum holds: the last ENT/32 bits are the first ENT/32 bits
// of the SHA-256 of the entropy (BIP-39, «Generating the mnemonic»).
func validMnemonic(phrase string) bool {
	words := strings.Fields(strings.ToLower(phrase))
	if !bip39Lengths[len(words)] {
		return false
	}
	bits := new(big.Int)
	for _, w := range words {
		i, ok := bip39Index[w]
		if !ok {
			return false
		}
		bits.Lsh(bits, 11)
		bits.Or(bits, big.NewInt(int64(i)))
	}
	total := len(words) * 11
	cs := total / 33 // checksum bits: ENT/32, with ENT + CS = 11 × words
	ent := total - cs
	checksum := new(big.Int).And(bits, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(cs)), big.NewInt(1)))
	entropy := new(big.Int).Rsh(bits, uint(cs)).FillBytes(make([]byte, ent/8))
	sum := sha256.Sum256(entropy)
	want := new(big.Int).Rsh(new(big.Int).SetBytes(sum[:1]), uint(8-cs))
	return checksum.Cmp(want) == 0
}

// seedWords is how many words a recovery phrase has, when value holds only
// words of the English BIP-39 list, at least twelve of them, after a
// variable's name and separator (NAME=, NAME:) and a quote are removed. It is
// what decides a preview without letters (Redact), so it does not ask for a
// valid checksum or an exact length: any such run of words is treated as a
// phrase.
func seedWords(value string) (int, bool) {
	v := strings.TrimSpace(value)
	if loc := keywordValue.FindStringIndex(v); loc != nil && strings.ContainsAny(v[:loc[1]], "=:") {
		v = v[loc[1]:]
	}
	v = strings.Trim(v, "\"' \t")
	words := strings.Fields(strings.ToLower(v))
	if len(words) < 12 {
		return 0, false
	}
	for _, w := range words {
		if _, ok := bip39Index[w]; !ok {
			return 0, false
		}
	}
	return len(words), true
}

// SeedPreview is the preview of a wallet recovery phrase: no character of it,
// only how many words it has (invariant 3, BV-343).
func SeedPreview(words int) string {
	return "recovery phrase · " + strconv.Itoa(words) + " words"
}

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// base58Decode decodes s in Bitcoin's base58 alphabet; ok is false for a
// character outside it.
func base58Decode(s string) ([]byte, bool) {
	n := new(big.Int)
	radix := big.NewInt(58)
	for i := 0; i < len(s); i++ {
		d := strings.IndexByte(base58Alphabet, s[i])
		if d < 0 {
			return nil, false
		}
		n.Mul(n, radix)
		n.Add(n, big.NewInt(int64(d)))
	}
	out := n.Bytes()
	zeros := 0
	for zeros < len(s) && s[zeros] == '1' {
		zeros++
	}
	return append(make([]byte, zeros), out...), true
}

// validWIF reports a Bitcoin mainnet private key in Wallet Import Format: the
// base58check of 0x80, 32 bytes of key and, for a compressed key, 0x01, whose
// last 4 bytes are the first 4 of the double SHA-256 of the rest
// (bitcoin/bitcoin src/key_io.cpp, DecodeSecret).
func validWIF(s string) bool {
	b, ok := base58Decode(strings.TrimSpace(s))
	if !ok || (len(b) != 37 && len(b) != 38) || b[0] != 0x80 {
		return false
	}
	if len(b) == 38 && b[33] != 0x01 {
		return false
	}
	payload, check := b[:len(b)-4], b[len(b)-4:]
	first := sha256.Sum256(payload)
	second := sha256.Sum256(first[:])
	return bytes.Equal(second[:4], check)
}
