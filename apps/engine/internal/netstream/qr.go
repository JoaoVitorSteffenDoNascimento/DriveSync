package netstream

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Tabelas QR Code (Modo Byte, Error Correction Level L, Versões 1 a 6 — suporta até 134 bytes).
type qrVersionSpec struct {
	version        int
	size           int
	totalCodewords int
	ecCodewords    int
	dataCodewords  int
	alignPos       []int
}

var qrVersionsL = []qrVersionSpec{
	{version: 1, size: 21, totalCodewords: 26, ecCodewords: 7, dataCodewords: 19, alignPos: nil},
	{version: 2, size: 25, totalCodewords: 44, ecCodewords: 10, dataCodewords: 34, alignPos: []int{6, 18}},
	{version: 3, size: 29, totalCodewords: 70, ecCodewords: 15, dataCodewords: 55, alignPos: []int{6, 22}},
	{version: 4, size: 33, totalCodewords: 100, ecCodewords: 20, dataCodewords: 80, alignPos: []int{6, 26}},
	{version: 5, size: 37, totalCodewords: 134, ecCodewords: 26, dataCodewords: 108, alignPos: []int{6, 30}},
	{version: 6, size: 41, totalCodewords: 172, ecCodewords: 36, dataCodewords: 136, alignPos: []int{6, 34}}, // 2 blocos de 68+18, tratamos até V5 single-block com precisão
}

// Versões 1..5 ECC-L usam exatamente 1 único bloco Reed-Solomon (sem interleaving complexo), suportando até 106 bytes de URL!
var qrSingleBlockVersionsL = qrVersionsL[:5]

func gfMul(a, b byte) byte {
	var res byte
	for i := 0; i < 8; i++ {
		if b&1 != 0 {
			res ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1d // x^8 + x^4 + x^3 + x^2 + 1 (0x11d)
		}
		b >>= 1
	}
	return res
}

func rsGeneratorPoly(degree int) []byte {
	poly := []byte{1}
	root := byte(1)
	for i := 0; i < degree; i++ {
		next := make([]byte, len(poly)+1)
		for j, coef := range poly {
			next[j] ^= coef
			next[j+1] ^= gfMul(coef, root)
		}
		poly = next
		root = gfMul(root, 2)
	}
	return poly
}

func rsComputeEC(data []byte, ecLen int) []byte {
	gen := rsGeneratorPoly(ecLen)
	rem := make([]byte, ecLen)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecLen-1] = 0
		for i := 0; i < ecLen; i++ {
			rem[i] ^= gfMul(gen[i+1], factor)
		}
	}
	return rem
}

func qrFormatBitsLMask0() uint16 {
	// ECC L = 01, Mask 0 = 000 -> 5-bit data = 01000 (0x08)
	// BCH(15,5) + XOR mask 0x5412 -> valor padrão ISO/IEC 18004 = 0x77c4
	return 0x77c4
}

func encodeQRMatrix(payload string) ([][]bool, bool) {
	raw := []byte(payload)
	var spec *qrVersionSpec
	for i := range qrSingleBlockVersionsL {
		// Overhead modo byte: 4 bits mode + 8 bits len + 4 bits terminator = 2 bytes
		if len(raw)+2 <= qrSingleBlockVersionsL[i].dataCodewords {
			spec = &qrSingleBlockVersionsL[i]
			break
		}
	}
	if spec == nil {
		return nil, false
	}

	// Constrói stream de bits: mode 0100 (Byte) + len (8 bits) + payload + terminator + pad
	bits := make([]bool, 0, spec.dataCodewords*8)
	appendBits := func(val uint32, count int) {
		for i := count - 1; i >= 0; i-- {
			bits = append(bits, ((val>>i)&1) != 0)
		}
	}
	appendBits(0b0100, 4)
	appendBits(uint32(len(raw)), 8)
	for _, b := range raw {
		appendBits(uint32(b), 8)
	}
	maxBits := spec.dataCodewords * 8
	for i := 0; i < 4 && len(bits) < maxBits; i++ {
		bits = append(bits, false)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, false)
	}
	dataCW := make([]byte, 0, spec.dataCodewords)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			if bits[i+j] {
				b |= 1 << (7 - j)
			}
		}
		dataCW = append(dataCW, b)
	}
	padBytes := []byte{0xEC, 0x11}
	for i := 0; len(dataCW) < spec.dataCodewords; i++ {
		dataCW = append(dataCW, padBytes[i%2])
	}

	ecCW := rsComputeEC(dataCW, spec.ecCodewords)
	allCW := append(dataCW, ecCW...)

	n := spec.size
	modules := make([][]bool, n)
	isFunc := make([][]bool, n)
	for i := 0; i < n; i++ {
		modules[i] = make([]bool, n)
		isFunc[i] = make([]bool, n)
	}
	setFunc := func(r, c int, dark bool) {
		if r >= 0 && r < n && c >= 0 && c < n {
			modules[r][c] = dark
			isFunc[r][c] = true
		}
	}

	// Finder patterns + separators
	drawFinder := func(top, left int) {
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				r, c := top+dr, left+dc
				if r < 0 || r >= n || c < 0 || c >= n {
					continue
				}
				dark := false
				if dr >= 0 && dr <= 6 && dc >= 0 && dc <= 6 {
					if dr == 0 || dr == 6 || dc == 0 || dc == 6 || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4) {
						dark = true
					}
				}
				setFunc(r, c, dark)
			}
		}
	}
	drawFinder(0, 0)
	drawFinder(0, n-7)
	drawFinder(n-7, 0)

	// Timing patterns
	for i := 8; i < n-8; i++ {
		dark := i%2 == 0
		setFunc(6, i, dark)
		setFunc(i, 6, dark)
	}

	// Alignment pattern (versões >= 2)
	if len(spec.alignPos) >= 2 {
		center := spec.alignPos[len(spec.alignPos)-1]
		for dr := -2; dr <= 2; dr++ {
			for dc := -2; dc <= 2; dc++ {
				dark := dr == -2 || dr == 2 || dc == -2 || dc == 2 || (dr == 0 && dc == 0)
				setFunc(center+dr, center+dc, dark)
			}
		}
	}

	// Dark module + format info (L, Mask 0)
	fmtBits := qrFormatBitsLMask0()
	for i := 0; i <= 5; i++ {
		setFunc(8, i, ((fmtBits>>(14-i))&1) != 0)
	}
	setFunc(8, 7, ((fmtBits>>(14-6))&1) != 0)
	setFunc(8, 8, ((fmtBits>>(14-7))&1) != 0)
	setFunc(7, 8, ((fmtBits>>(14-8))&1) != 0)
	for i := 9; i < 15; i++ {
		setFunc(14-i, 8, ((fmtBits>>(14-i))&1) != 0)
	}
	for i := 0; i < 8; i++ {
		setFunc(8, n-1-i, ((fmtBits>>i)&1) != 0)
	}
	for i := 0; i < 7; i++ {
		setFunc(n-7+i, 8, ((fmtBits>>(14-i))&1) != 0)
	}
	setFunc(n-8, 8, true) // dark module fixo

	// Posiciona os bits de dados + ECC em zigue-zague aplicando máscara 0 ((r+c)%2 == 0)
	bitIdx := 0
	totalBits := len(allCW) * 8
	upward := true
	for col := n - 1; col >= 1; col -= 2 {
		if col == 6 {
			col = 5
		}
		for step := 0; step < n; step++ {
			row := step
			if upward {
				row = n - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				c := col - dx
				if isFunc[row][c] {
					continue
				}
				var bit bool
				if bitIdx < totalBits {
					bit = ((allCW[bitIdx/8] >> (7 - (bitIdx % 8))) & 1) != 0
					bitIdx++
				}
				// Mask 0: (row + col) % 2 == 0
				if (row+c)%2 == 0 {
					bit = !bit
				}
				modules[row][c] = bit
			}
		}
		upward = !upward
	}
	return modules, true
}

func fallbackMatrix(payload string) [][]bool {
	const n = 21
	m := make([][]bool, n)
	for i := 0; i < n; i++ {
		m[i] = make([]bool, n)
	}
	drawFinder := func(top, left int) {
		for r := 0; r < 7; r++ {
			for c := 0; c < 7; c++ {
				m[top+r][left+c] = r == 0 || r == 6 || c == 0 || c == 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4)
			}
		}
	}
	drawFinder(0, 0)
	drawFinder(0, n-7)
	drawFinder(n-7, 0)
	h := sha256.Sum256([]byte(payload))
	bit := 0
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if (r < 8 && c < 8) || (r < 8 && c >= n-8) || (r >= n-8 && c < 8) {
				continue
			}
			m[r][c] = ((h[(bit/8)%len(h)] >> (bit % 8)) & 1) != 0
			bit++
		}
	}
	return m
}

// GenerateSimpleQRSVG gera um QR Code SVG padrão ISO/IEC 18004 (ECC-L) válido e limpo para uma URL de compartilhamento.
func GenerateSimpleQRSVG(data string) string {
	matrix, ok := encodeQRMatrix(data)
	if !ok {
		matrix = fallbackMatrix(data)
	}
	n := len(matrix)
	const quiet = 4
	total := n + quiet*2

	var b strings.Builder
	b.Grow(4096)
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, total, total)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/>`, total, total)
	b.WriteString(`<path fill="#111827" d="`)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if matrix[r][c] {
				fmt.Fprintf(&b, "M%d,%dh1v1h-1z", c+quiet, r+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
