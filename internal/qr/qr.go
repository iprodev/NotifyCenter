// Package qr makes QR codes: byte mode, error correction level M, versions
// 1 to 10 (up to 213 bytes), which is plenty for a sign-in setup link.
package qr

import (
	"errors"
	"strconv"
	"strings"
)

// version describes one QR size at error correction level M.
type version struct {
	ecPerBlock int   // error correction codewords per block
	blocks     []int // data codewords of each block
	align      []int // centres of the alignment patterns
}

var versions = [...]version{
	1:  {10, []int{16}, nil},
	2:  {16, []int{28}, []int{6, 18}},
	3:  {26, []int{44}, []int{6, 22}},
	4:  {18, []int{32, 32}, []int{6, 26}},
	5:  {24, []int{43, 43}, []int{6, 30}},
	6:  {16, []int{27, 27, 27, 27}, []int{6, 34}},
	7:  {18, []int{31, 31, 31, 31}, []int{6, 22, 38}},
	8:  {22, []int{38, 38, 39, 39}, []int{6, 24, 42}},
	9:  {22, []int{36, 36, 36, 37, 37}, []int{6, 26, 46}},
	10: {26, []int{43, 43, 43, 43, 44}, []int{6, 28, 50}},
}

func (v version) dataBytes() int {
	n := 0
	for _, b := range v.blocks {
		n += b
	}
	return n
}

// Code is a QR code: Size modules a side; Dark[y][x] is true for a dark one.
type Code struct {
	Size    int
	Dark    [][]bool
	Version int // 1 to 10
	Mask    int // which of the eight masks was used
}

// ErrTooLong means the text does not fit the largest size this package makes.
var ErrTooLong = errors.New("qr: the text is too long")

// Encode makes the QR code of text.
func Encode(text string) (*Code, error) {
	data := []byte(text)
	ver := 0
	for v := 1; v < len(versions); v++ {
		// 4 bits of mode and 8 or 16 of length come before the data.
		head := 12
		if v >= 10 {
			head = 20
		}
		if len(data)*8+head <= versions[v].dataBytes()*8 {
			ver = v
			break
		}
	}
	if ver == 0 {
		return nil, ErrTooLong
	}
	spec := versions[ver]

	// The bit stream: mode, length, data, terminator and padding.
	var bits bitBuffer
	bits.put(0b0100, 4)
	if ver >= 10 {
		bits.put(uint(len(data)), 16)
	} else {
		bits.put(uint(len(data)), 8)
	}
	for _, b := range data {
		bits.put(uint(b), 8)
	}
	capacity := spec.dataBytes() * 8
	bits.put(0, min(4, capacity-bits.n))
	bits.put(0, (8-bits.n%8)%8)
	for pad := uint(0xEC); bits.n < capacity; pad ^= 0xEC ^ 0x11 {
		bits.put(pad, 8)
	}

	// Split into blocks, add error correction, interleave.
	gen := generator(spec.ecPerBlock)
	var dataBlocks, ecBlocks [][]byte
	pos := 0
	for _, n := range spec.blocks {
		block := bits.bytes[pos : pos+n]
		pos += n
		dataBlocks = append(dataBlocks, block)
		ecBlocks = append(ecBlocks, remainder(block, gen))
	}
	var codewords []byte
	for i := 0; i < spec.blocks[len(spec.blocks)-1]; i++ {
		for _, b := range dataBlocks {
			if i < len(b) {
				codewords = append(codewords, b[i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for _, b := range ecBlocks {
			codewords = append(codewords, b[i])
		}
	}

	size := 17 + 4*ver
	m := &matrix{size: size, dark: grid(size), fixed: grid(size)}
	m.drawFixed(ver, spec.align)
	m.drawData(codewords)

	// Pick the mask that looks least like the fixed patterns.
	best, bestScore := 0, -1
	for mask := 0; mask < 8; mask++ {
		m.applyMask(mask)
		m.drawFormat(mask)
		if score := m.penalty(); bestScore < 0 || score < bestScore {
			best, bestScore = mask, score
		}
		m.applyMask(mask) // undo
	}
	m.applyMask(best)
	m.drawFormat(best)
	return &Code{Size: size, Dark: m.dark, Version: ver, Mask: best}, nil
}

// SVG draws the code with a quiet zone of four modules, scale pixels a module.
func (c *Code) SVG(scale int) string {
	const quiet = 4
	total := (c.Size + 2*quiet) * scale
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ` + strconv.Itoa(c.Size+2*quiet) + ` ` + strconv.Itoa(c.Size+2*quiet) +
		`" width="` + strconv.Itoa(total) + `" height="` + strconv.Itoa(total) + `" shape-rendering="crispEdges">`)
	b.WriteString(`<rect width="100%" height="100%" fill="#fff"/><path fill="#000" d="`)
	for y, row := range c.Dark {
		for x := 0; x < len(row); x++ {
			if !row[x] {
				continue
			}
			run := 1
			for x+run < len(row) && row[x+run] {
				run++
			}
			b.WriteString("M" + strconv.Itoa(x+quiet) + " " + strconv.Itoa(y+quiet) + "h" + strconv.Itoa(run) + "v1h-" + strconv.Itoa(run) + "z")
			x += run - 1
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}

type bitBuffer struct {
	bytes []byte
	n     int
}

func (b *bitBuffer) put(v uint, count int) {
	for i := count - 1; i >= 0; i-- {
		if b.n%8 == 0 {
			b.bytes = append(b.bytes, 0)
		}
		if v>>uint(i)&1 == 1 {
			b.bytes[b.n/8] |= 0x80 >> uint(b.n%8)
		}
		b.n++
	}
}

// ---------------------------------------------------------------------------
// Reed-Solomon over GF(256) with the polynomial x^8+x^4+x^3+x^2+1.

func gfMul(a, b byte) byte {
	var z int
	x, y := int(a), int(b)
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x11D
		z ^= (y >> uint(i) & 1) * x
	}
	return byte(z)
}

// generator returns the coefficients of the generator polynomial of the
// given degree, highest power first, without the leading 1.
func generator(degree int) []byte {
	g := make([]byte, degree)
	g[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			g[j] = gfMul(g[j], root)
			if j+1 < degree {
				g[j] ^= g[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return g
}

// remainder returns the error correction codewords of data.
func remainder(data, gen []byte) []byte {
	r := make([]byte, len(gen))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i, g := range gen {
			r[i] ^= gfMul(g, f)
		}
	}
	return r
}

// ---------------------------------------------------------------------------
// The module grid.

type matrix struct {
	size  int
	dark  [][]bool
	fixed [][]bool // finder, timing, alignment and format modules: not data
}

func grid(n int) [][]bool {
	g := make([][]bool, n)
	for i := range g {
		g[i] = make([]bool, n)
	}
	return g
}

func (m *matrix) set(x, y int, dark bool) {
	m.dark[y][x], m.fixed[y][x] = dark, true
}

func (m *matrix) drawFixed(ver int, align []int) {
	n := m.size
	// Timing patterns.
	for i := 0; i < n; i++ {
		m.set(6, i, i%2 == 0)
		m.set(i, 6, i%2 == 0)
	}
	// Finder patterns with their separators, in three corners.
	for _, c := range [][2]int{{3, 3}, {n - 4, 3}, {3, n - 4}} {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := c[0]+dx, c[1]+dy
				if x < 0 || x >= n || y < 0 || y >= n {
					continue
				}
				d := max(abs(dx), abs(dy))
				m.set(x, y, d != 2 && d != 4)
			}
		}
	}
	// Alignment patterns, except where the finders are.
	for i, cy := range align {
		for j, cx := range align {
			last := len(align) - 1
			if (i == 0 && j == 0) || (i == 0 && j == last) || (i == last && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					m.set(cx+dx, cy+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	// Room for the format bits, and the module that is always dark.
	m.drawFormat(0)
	// Version bits, from version 7.
	if ver >= 7 {
		rem := ver
		for i := 0; i < 12; i++ {
			rem = rem<<1 ^ (rem>>11)*0x1F25
		}
		bits := ver<<12 | rem
		for i := 0; i < 18; i++ {
			bit := bits>>uint(i)&1 == 1
			a, b := n-11+i%3, i/3
			m.set(a, b, bit)
			m.set(b, a, bit)
		}
	}
}

// drawFormat writes the error correction level (M) and the mask.
func (m *matrix) drawFormat(mask int) {
	const levelM = 0
	data := levelM<<3 | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return bits>>uint(i)&1 == 1 }
	n := m.size
	for i := 0; i <= 5; i++ {
		m.set(8, i, bit(i))
	}
	m.set(8, 7, bit(6))
	m.set(8, 8, bit(7))
	m.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		m.set(14-i, 8, bit(i))
	}
	for i := 0; i < 8; i++ {
		m.set(n-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		m.set(8, n-15+i, bit(i))
	}
	m.set(8, n-8, true)
}

// drawData places the codewords in the zigzag from the bottom right.
func (m *matrix) drawData(codewords []byte) {
	n := m.size
	i := 0
	for right := n - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := 0; vert < n; vert++ {
			for j := 0; j < 2; j++ {
				x := right - j
				upward := (right+1)&2 == 0
				y := vert
				if upward {
					y = n - 1 - vert
				}
				if m.fixed[y][x] || i >= len(codewords)*8 {
					continue
				}
				m.dark[y][x] = codewords[i/8]>>(7-uint(i%8))&1 == 1
				i++
			}
		}
	}
}

func (m *matrix) applyMask(mask int) {
	for y := 0; y < m.size; y++ {
		for x := 0; x < m.size; x++ {
			if m.fixed[y][x] {
				continue
			}
			var flip bool
			switch mask {
			case 0:
				flip = (x+y)%2 == 0
			case 1:
				flip = y%2 == 0
			case 2:
				flip = x%3 == 0
			case 3:
				flip = (x+y)%3 == 0
			case 4:
				flip = (x/3+y/2)%2 == 0
			case 5:
				flip = x*y%2+x*y%3 == 0
			case 6:
				flip = (x*y%2+x*y%3)%2 == 0
			case 7:
				flip = ((x+y)%2+x*y%3)%2 == 0
			}
			if flip {
				m.dark[y][x] = !m.dark[y][x]
			}
		}
	}
}

// penalty scores how much the code looks like the fixed patterns; lower is
// better. These are the four rules of the standard.
func (m *matrix) penalty() int {
	n := m.size
	score := 0
	line := func(get func(i, j int) bool) {
		for i := 0; i < n; i++ {
			run, colour := 0, false
			var history [7]int
			// add records a finished run; the edge before the first one counts as light.
			add := func(r int) {
				if history[0] == 0 {
					r += n
				}
				copy(history[1:], history[:6])
				history[0] = r
			}
			// finders counts 1:1:3:1:1 patterns with four light modules on a side.
			finders := func() int {
				c := history[1]
				core := c > 0 && history[2] == c && history[3] == c*3 && history[4] == c && history[5] == c
				k := 0
				if core && history[0] >= c*4 && history[6] >= c {
					k++
				}
				if core && history[6] >= c*4 && history[0] >= c {
					k++
				}
				return k
			}
			for j := 0; j < n; j++ {
				if get(i, j) == colour {
					run++
					if run == 5 {
						score += 3
					} else if run > 5 {
						score++
					}
					continue
				}
				add(run)
				if !colour {
					score += finders() * 40
				}
				colour, run = get(i, j), 1
			}
			// The end of the line, with the light edge after it.
			if colour {
				add(run)
				run = 0
			}
			add(run + n)
			score += finders() * 40
		}
	}
	line(func(i, j int) bool { return m.dark[i][j] })
	line(func(i, j int) bool { return m.dark[j][i] })
	// 2x2 blocks of one colour.
	for y := 0; y < n-1; y++ {
		for x := 0; x < n-1; x++ {
			c := m.dark[y][x]
			if c == m.dark[y][x+1] && c == m.dark[y+1][x] && c == m.dark[y+1][x+1] {
				score += 3
			}
		}
	}
	// The balance of dark and light.
	dark := 0
	for _, row := range m.dark {
		for _, d := range row {
			if d {
				dark++
			}
		}
	}
	total := n * n
	k := (abs(dark*20-total*10)+total-1)/total - 1
	return score + k*10
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}
