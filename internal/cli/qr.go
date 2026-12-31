package cli

import (
	"fmt"
	"strings"
)

// Minimal QR encoder: Version 1, error correction M, mask 0, byte mode, payload
// up to 14 bytes. This is the same small algorithm verified against zbar in
// INV.OS; bin payloads are "INV:1101" (8 bytes), so a full QR library would be
// far more code than the product needs.
func qrMatrix(text string) [][]int {
	bytes := []byte(text)
	if len(bytes) > 14 {
		return nil
	}
	var exp [512]int
	var log [256]int
	x := 1
	for i := 0; i < 255; i++ {
		exp[i] = x
		log[x] = i
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < 512; i++ {
		exp[i] = exp[i-255]
	}
	var bits []int
	push := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, (v>>i)&1)
		}
	}
	push(4, 4)
	push(len(bytes), 8)
	for _, b := range bytes {
		push(int(b), 8)
	}
	rem := 128 - len(bits)
	if rem > 4 {
		rem = 4
	}
	push(0, rem)
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}
	var data []int
	for i := 0; i < len(bits); i += 8 {
		v := 0
		for _, b := range bits[i : i+8] {
			v = (v << 1) | b
		}
		data = append(data, v)
	}
	pad := []int{0xEC, 0x11}
	for pi := 0; len(data) < 16; pi++ {
		data = append(data, pad[pi%2])
	}
	// Generator polynomial for 10 ECC codewords, descending coefficients.
	gen := []int{1}
	for i := 0; i < 10; i++ {
		ng := make([]int, len(gen)+1)
		for j, g := range gen {
			ng[j] ^= g
			ng[j+1] ^= exp[(log[g]+i)%255]
		}
		gen = ng
	}
	msg := append(append([]int{}, data...), make([]int, 10)...)
	for i := 0; i < 16; i++ {
		c := msg[i]
		if c == 0 {
			continue
		}
		l := log[c]
		for j, g := range gen {
			msg[i+j] ^= exp[(l+log[g])%255]
		}
	}
	all := append(append([]int{}, data...), msg[16:26]...)

	const n = 21
	m := make([][]int, n)
	for i := range m {
		m[i] = make([]int, n)
		for j := range m[i] {
			m[i][j] = -1
		}
	}
	finder := func(r, c int) {
		for i := -1; i < 8; i++ {
			for j := -1; j < 8; j++ {
				rr, cc := r+i, c+j
				if rr < 0 || rr >= n || cc < 0 || cc >= n {
					continue
				}
				on := i >= 0 && i < 7 && j >= 0 && j < 7 &&
					(i == 0 || i == 6 || j == 0 || j == 6 || (i >= 2 && i <= 4 && j >= 2 && j <= 4))
				if on {
					m[rr][cc] = 1
				} else {
					m[rr][cc] = 0
				}
			}
		}
	}
	finder(0, 0)
	finder(0, n-7)
	finder(n-7, 0)
	for i := 8; i < n-8; i++ {
		v := 0
		if i%2 == 0 {
			v = 1
		}
		m[6][i] = v
		m[i][6] = v
	}
	// Format info: (EC M, mask 0) = 0x5412, MSB-first.
	const format = 0x5412
	fbits := make([]int, 15)
	for i := range fbits {
		fbits[i] = (format >> (14 - i)) & 1
	}
	for i := 0; i < 6; i++ {
		m[8][i] = fbits[i]
	}
	m[8][7] = fbits[6]
	m[8][8] = fbits[7]
	m[7][8] = fbits[8]
	for i := 9; i < 15; i++ {
		m[14-i][8] = fbits[i]
	}
	for i := 0; i < 7; i++ {
		m[n-1-i][8] = fbits[i]
	}
	for i := 7; i < 15; i++ {
		m[8][n-15+i] = fbits[i]
	}
	m[n-8][8] = 1

	var allBits []int
	for _, b := range all {
		for i := 7; i >= 0; i-- {
			allBits = append(allBits, (b>>i)&1)
		}
	}
	bi := 0
	up := true
	for col := n - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}
		for k := 0; k < n; k++ {
			row := k
			if up {
				row = n - 1 - k
			}
			for _, c2 := range []int{col, col - 1} {
				if m[row][c2] != -1 {
					continue
				}
				v := 0
				if bi < len(allBits) {
					v = allBits[bi]
				}
				bi++
				if (row+c2)%2 == 0 {
					v ^= 1
				}
				m[row][c2] = v
			}
		}
		up = !up
	}
	return m
}

func qrSVG(text string) string {
	m := qrMatrix(text)
	if m == nil {
		return ""
	}
	const n = 21
	const q = 2
	const s = n + 2*q
	var b strings.Builder
	fmt.Fprintf(&b, `<svg width="%d" height="%d" viewBox="0 0 %d %d" xmlns="http://www.w3.org/2000/svg" shape-rendering="crispEdges" role="img" aria-label="QR bin label">`, s, s, s, s)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><g fill="#000">`, s, s)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if m[r][c] == 1 {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="1" height="1"/>`, c+q, r+q)
			}
		}
	}
	b.WriteString(`</g></svg>`)
	return b.String()
}
