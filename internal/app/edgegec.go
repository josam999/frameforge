package app

// The Sec-MS-GEC v2 token: "<cs64>-<sha256>" over "<ticks><public token>".
// The hash is a modified SHA-256 with a precomputed first-block prefix and
// adjusted constants, plus a small CS64 mixer. Ported to Go from the scheme
// every Edge TTS client computes locally; the token embeds no secret, only
// the public client token and the current 5-minute window.

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"
	"time"
)

var gecSHA256K = [64]uint32{
	0x428A2F98, 0x71374491, 0xB5C0FBCF, 0xE9B5DBA5, 0x3956C25B, 0x59F111F1, 0x923F82A4, 0xAB1C5ED5,
	0xD807AA98, 0x12835B01, 0x243185BE, 0x550C7DC3, 0x72BE5D74, 0x80DEB1FE, 0x9BDC06A7, 0xC19BF174,
	0xE49B69C1, 0xEFBE4786, 0x0FC19DC6, 0x240CA1CC, 0x2DE92C6F, 0x4A7484AA, 0x5CB0A9DC, 0x76F988DA,
	0x983E5152, 0xA831C66D, 0xB00327C8, 0xBF597FC7, 0xC6E00BF3, 0xD5A79147, 0x06CA6351, 0x14292967,
	0x27B70A85, 0x2E1B2138, 0x4D2C6DFC, 0x53380D13, 0x650A7354, 0x766A0ABB, 0x81C2C92E, 0x92722C85,
	0xA2BFE8A1, 0xA81A664B, 0xC24B8B70, 0xC76C51A3, 0xD192E819, 0xD6990624, 0xF40E3585, 0x106AA070,
	0x19A4C116, 0x1E376C08, 0x2748774C, 0x34B0BCB5, 0x391C0CB3, 0x4ED8AA4A, 0x5B9CCA4F, 0x682E6FF3,
	0x748F82EE, 0x78A5636F, 0x84C87814, 0x8CC70208, 0x90BEFFFA, 0xA4506CEB, 0xBEF9A3F7, 0xC67178F2,
}

var gecSHA256IV = [8]uint32{
	0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A, 0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19,
}

// state after the fixed prefix's first 14 rounds
var gecSHA256State = [8]uint32{
	0xFD9FBEA2, 0x91243CE7, 0xBE499094, 0xCD2E1E0A, 0x6C006F49, 0x04BD35AB, 0xFEB0A7E4, 0x03EFFBD2,
}

// precomputed schedule words 16..29 for the fixed prefix
var gecSHA256Schedule = [14]uint32{
	0xEB24BF9E, 0x1558691F, 0xA0C09EE2, 0x0CFA32BA, 0xA622EE8C, 0xD1DD9491, 0xC0DD25A0,
	0xF9E70AB6, 0xF0C31573, 0x7058CE4E, 0x7188E606, 0x00E5AB33, 0xD258B060, 0x72766564,
}

const (
	gecSHA256Adjust     = 0xC9DC06A7
	gecSigma0Adjust     = 0x059C0B80
	gecSigma1Adjust     = 0x000B92C0
	gecCS64Factor       = 0x82893933
	gecCS64Adjust0      = 0xF2F90B1A
	gecCS64Adjust1      = 0x0B1A0000
)

var gecCS64Coeffs = [14][2]uint32{
	{0xE82E91B1, 0xB32700D0}, {0x44DE24C6, 0x88DFF51D}, {0x3BEB65BC, 0x29514038},
	{0xC89C5933, 0xB328CBDF}, {0x8D1EC211, 0xD405B4D5}, {0x314EF5D5, 0x26E55F3C},
	{0xE92491B1, 0x607801C6}, {0xF0A5B9D5, 0x82B2C1FB}, {0x06064CF3, 0xFA51A3DA},
	{0xDA79FA60, 0x207CC464}, {0xBED20560, 0x3C3C74F3}, {0x89F9C9F8, 0xD2D14B61},
	{0x35FA38C6, 0xBB04A2C1}, {0xCB49E3C6, 0xC5626167},
}

func rol16(v uint32) uint32 { return bits.RotateLeft32(v, 16) }

func gecSigma0(x uint32) uint32 { return bits.RotateLeft32(x, -7) ^ bits.RotateLeft32(x, -18) ^ (x >> 3) }
func gecSigma1(x uint32) uint32 { return bits.RotateLeft32(x, -17) ^ bits.RotateLeft32(x, -19) ^ (x >> 10) }
func gecBigSigma0(x uint32) uint32 {
	return bits.RotateLeft32(x, -2) ^ bits.RotateLeft32(x, -13) ^ bits.RotateLeft32(x, -22)
}
func gecBigSigma1(x uint32) uint32 {
	return bits.RotateLeft32(x, -6) ^ bits.RotateLeft32(x, -11) ^ bits.RotateLeft32(x, -25)
}

// gecSHA256Rounds runs rounds [first,64) with the K table (index 14 replaced
// by the adjustment when resuming the prefix block at round 14).
func gecSHA256Rounds(state [8]uint32, words []uint32, first int) [8]uint32 {
	a, b, c, d, e, f, g, h := state[0], state[1], state[2], state[3], state[4], state[5], state[6], state[7]
	for i := first; i < 64; i++ {
		k := gecSHA256K[i]
		if i == 14 && first == 14 {
			k = gecSHA256Adjust
		}
		t1 := h + gecBigSigma1(e) + (g ^ (e & (f ^ g))) + k + words[i]
		t2 := gecBigSigma0(a) + ((a & b) | (c & (a | b)))
		a, b, c, d, e, f, g, h = t1+t2, a, b, c, d+t1, e, f, g
	}
	return [8]uint32{a, b, c, d, e, f, g, h}
}

func gecExpandSchedule(words []uint32, first int) []uint32 {
	for i := first; i < 64; i++ {
		x, y := words[i-2], words[i-15]
		words = append(words, gecSigma1(x)+words[i-7]+gecSigma0(y)+words[i-16])
	}
	return words
}

// gecSHA256Init computes the chaining state for the first 7 data bytes,
// resuming the precomputed fixed-prefix block at round 14.
func gecSHA256Init(data []byte) [8]uint32 {
	words := make([]uint32, 14, 64)
	words = append(words, uint32(data[0])<<16|uint32(data[1])<<8|uint32(data[2]))
	words = append(words, binary.BigEndian.Uint32(data[3:7]))
	for i := 16; i < 30; i++ {
		v := gecSHA256Schedule[i-16]
		if i-2 >= 14 {
			if i == 16 {
				v += gecSigma1(words[i-2]) ^ gecSigma1Adjust
			} else {
				v += gecSigma1(words[i-2])
			}
		}
		if i-7 >= 14 {
			v += words[i-7]
		}
		if i-15 >= 14 {
			if i == 29 {
				v += gecSigma0(words[i-15]) ^ gecSigma0Adjust
			} else {
				v += gecSigma0(words[i-15])
			}
		}
		words = append(words, v)
	}
	words = append(words,
		gecSigma1(words[28])+words[23]+gecSigma0(words[15])+words[14]+gecSHA256Adjust-gecSHA256K[14])
	words = gecExpandSchedule(words, 31)
	working := gecSHA256Rounds(gecSHA256State, words, 14)
	var out [8]uint32
	for i := range out {
		out[i] = gecSHA256IV[i] + working[i]
	}
	return out
}

// gecSHA256 is the service's modified SHA-256: a fixed prefix block resumed
// at round 14, then the data after its first 7 bytes, padded with a length
// of 57+len(data).
func gecSHA256(data []byte) []byte {
	length := 57 + len(data)
	padLen := ((55 - length) % 64 + 64) % 64
	padded := append([]byte{}, data[7:]...)
	padded = append(padded, 0x80)
	padded = append(padded, make([]byte, padLen)...)
	var lb [8]byte
	binary.BigEndian.PutUint64(lb[:], uint64(length)*8)
	padded = append(padded, lb[:]...)

	state := gecSHA256Init(data[:7])
	for off := 0; off < len(padded); off += 64 {
		words := make([]uint32, 16, 64)
		for i := 0; i < 16; i++ {
			words[i] = binary.BigEndian.Uint32(padded[off+4*i:])
		}
		words = gecExpandSchedule(words, 16)
		working := gecSHA256Rounds(state, words, 0)
		for i := range state {
			state[i] += working[i]
		}
	}
	out := make([]byte, 32)
	for i, w := range state {
		binary.BigEndian.PutUint32(out[4*i:], w)
	}
	return out
}

// gecCS64 mixes the token data with the digest into two 32-bit words.
func gecCS64(data []byte, digest []byte) (uint32, uint32) {
	keyA := binary.LittleEndian.Uint32(digest[:4]) | 1
	keyB := binary.LittleEndian.Uint32(digest[4:8]) | 1
	factors := [2]uint32{keyA * gecCS64Factor, keyB * gecCS64Factor}

	var terms, offsets []uint32
	for i, c := range gecCS64Coeffs {
		terms = append(terms, c[0]*factors[i%2])
		offsets = append(offsets, c[1])
	}

	// little-endian words of "\x00"+data, zero-padded to an even count
	d := append([]byte{0}, data...)
	for len(d)%4 != 0 {
		d = append(d, 0)
	}
	var ws []uint32
	for i := 0; i < len(d); i += 4 {
		ws = append(ws, binary.LittleEndian.Uint32(d[i:]))
	}
	if len(ws)%2 == 1 {
		ws = append(ws, 0)
	}

	for i, w := range ws {
		var term, offset uint32
		if i%2 == 0 {
			term = w * keyA
			offset = rol16(w) * 0xEF0569FB
		} else {
			term = w * keyB
			offset = rol16(w) * 0xC31713DB
		}
		if i == 0 {
			term += gecCS64Adjust0 * factors[0]
			offset += gecCS64Adjust1
		}
		terms = append(terms, term)
		offsets = append(offsets, offset)
	}

	var swapAcc, swapLast, state, acc uint32
	for i := 0; i < len(terms); i += 2 {
		x, y := terms[i], terms[i+1]
		t := rol16(offsets[i] + x)
		q := t * 0x76F50F34
		swapAcc += rol16(q)*0xC3EFEA97 + q
		t = rol16(offsets[i+1] + y)
		q = t * 0x1881CE3C
		swapLast = rol16(q)*0x35BD1EC9 + q
		swapAcc += swapLast

		state = state*keyA + x
		state = rol16(state) * 0xCF98B111
		state = rol16(state) * 0x87085B9F
		state = rol16(state) * 0x12CEB96D
		state = rol16(state) * 0x257E1D83
		acc += state
		t = state*keyB + y
		t = rol16(t) * 0xA27416F5
		t = rol16(t) * 0xD38396FF
		state = rol16(rol16(t)*0x7C932B89) * 0xBFA49F69
		acc += state
	}
	return swapLast ^ state, swapAcc ^ acc
}

// edgeGEC builds the current token: "<cs64>-<sha256>" in upper hex.
func edgeGEC() string {
	const winEpoch = 11644473600
	ticks := time.Now().Unix() + winEpoch
	ticks -= ticks % 300
	ticks *= 1e7
	return edgeGECFor(ticks)
}

func edgeGECFor(ticks int64) string {
	data := []byte(fmt.Sprintf("%d%s", ticks, edgeToken))
	digest := gecSHA256(data)
	c0, c1 := gecCS64(data, digest)
	var cs [8]byte
	binary.LittleEndian.PutUint32(cs[:4], c0)
	binary.LittleEndian.PutUint32(cs[4:], c1)
	return strings.ToUpper(fmt.Sprintf("%x-%x", cs, digest))
}
