package server

import (
	"fmt"
	"strings"
)

// qrEncodeSVG encodes a short URL/text as a QR code (byte mode, EC level M,
// versions 1-6, mask 0) using only the Go standard library. Versions 1-6 hold
// up to 106 payload bytes at level M, enough for a local/LAN/Tailscale phone URL
// with the INVC base path. No external QR library or CDN is required.
func qrEncodeSVG(text string) string {
	if text == "" || len(text) > 106 {
		return ""
	}
	data := []byte(text)
	const (
		ecM = 0
	)
	type verSpec struct {
		size, dataCW, ecCW, blocks int
	}
	specs := []verSpec{
		{21, 16, 10, 1},  // v1-M
		{25, 28, 16, 1},  // v2-M
		{29, 44, 26, 1},  // v3-M
		{33, 64, 18, 2},  // v4-M (total 100: 2x(32+18))
		{37, 86, 24, 2},  // v5-M (total 134: 2x(43+24))
		{41, 108, 16, 4}, // v6-M (total 172: 4x(27+16))
	}
	needBits := 4 + 8 + 8*len(data)
	vi := -1
	for i, sp := range specs {
		if needBits <= sp.dataCW*8 {
			vi = i
			break
		}
	}
	if vi < 0 {
		return ""
	}
	sp := specs[vi]
	n := sp.size

	// --- LBCC Reed-Solomon GF(256) helpers (poly 0x11d) ---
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
	rsGenerator := func(ecLen int) []int {
		gen := []int{1}
		for i := 0; i < ecLen; i++ {
			ng := make([]int, len(gen)+1)
			for j, g := range gen {
				ng[j] ^= g
				ng[j+1] ^= exp[(log[g]+i)%255]
			}
			gen = ng
		}
		return gen
	}
	rsEncode := func(msg []int, ecLen int) []int {
		gen := rsGenerator(ecLen)
		work := append(append([]int{}, msg...), make([]int, ecLen)...)
		for i := 0; i < len(msg); i++ {
			c := work[i]
			if c == 0 {
				continue
			}
			l := log[c]
			for j, g := range gen {
				work[i+j] ^= exp[(l+log[g])%255]
			}
		}
		return work[len(msg):]
	}

	// --- Build data bitstream: mode 0100 + 8-bit length + bytes ---
	var bits []int
	pushBits := func(v, count int) {
		for i := count - 1; i >= 0; i-- {
			bits = append(bits, (v>>i)&1)
		}
	}
	pushBits(4, 4)
	pushBits(len(data), 8)
	for _, b := range data {
		pushBits(int(b), 8)
	}
	// Terminator up to 4 zero bits, then pad to codeword boundary.
	for i := 0; i < 4 && len(bits) < sp.dataCW*8; i++ {
		bits = append(bits, 0)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}
	codewords := make([]int, 0, sp.dataCW)
	for i := 0; i < len(bits); i += 8 {
		v := 0
		for _, b := range bits[i : i+8] {
			v = (v << 1) | b
		}
		codewords = append(codewords, v)
	}
	pads := []int{0xEC, 0x11}
	for pi := 0; len(codewords) < sp.dataCW; pi++ {
		codewords = append(codewords, pads[pi%2])
	}

	// --- Split into blocks, compute EC, interleave ---
	dataPerBlock := sp.dataCW / sp.blocks
	var dataBlocks [][]int
	var ecBlocks [][]int
	for b := 0; b < sp.blocks; b++ {
		block := append([]int{}, codewords[b*dataPerBlock:(b+1)*dataPerBlock]...)
		dataBlocks = append(dataBlocks, block)
		ecBlocks = append(ecBlocks, rsEncode(block, sp.ecCW))
	}
	var all []int
	for i := 0; i < dataPerBlock; i++ {
		for b := 0; b < sp.blocks; b++ {
			all = append(all, dataBlocks[b][i])
		}
	}
	for i := 0; i < sp.ecCW; i++ {
		for b := 0; b < sp.blocks; b++ {
			all = append(all, ecBlocks[b][i])
		}
	}

	// --- Matrix with function patterns ---
	m := make([][]int, n)
	for i := range m {
		m[i] = make([]int, n)
		for j := range m[i] {
			m[i][j] = -1
		}
	}
	placeFinder := func(r, c int) {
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
	placeFinder(0, 0)
	placeFinder(0, n-7)
	placeFinder(n-7, 0)
	for i := 8; i < n-8; i++ {
		v := 0
		if i%2 == 0 {
			v = 1
		}
		m[6][i] = v
		m[i][6] = v
	}
	// Alignment patterns (versions 2-6): centers at 6 and n-7 for v2-6 here.
	if vi >= 1 {
		c := n - 7
		placeAlign := func(r, cc int) {
			for i := -2; i <= 2; i++ {
				for j := -2; j <= 2; j++ {
					on := i == -2 || i == 2 || j == -2 || j == 2 || (i == 0 && j == 0)
					if r+i < 0 || r+i >= n || cc+j < 0 || cc+j >= n {
						continue
					}
					// skip modules overlapping finders
					if m[r+i][cc+j] != -1 {
						continue
					}
					if on {
						m[r+i][cc+j] = 1
					} else {
						m[r+i][cc+j] = 0
					}
				}
			}
		}
		if !(c == 6) {
			placeAlign(c, c)
		}
	}
	// Format info EC M + mask 0 = 0x5412.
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
	// Reserve format areas not explicitly covered above (alignment etc.).
	// Data placement skip handles all non -1 modules.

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
				if (row+c2)%2 == 0 { // mask 0
					v ^= 1
				}
				m[row][c2] = v
			}
		}
		up = !up
	}

	const quiet = 4
	size := n + quiet*2
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="Phone access QR code"><rect width="%d" height="%d" fill="#fff"/><g fill="#000">`, size, size, size, size, size, size)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if m[r][c] == 1 {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="1" height="1"/>`, c+quiet, r+quiet)
			}
		}
	}
	b.WriteString("</g></svg>")
	_ = ecM
	return b.String()
}
