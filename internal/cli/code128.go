package cli

import (
	"fmt"
	"strings"
)

// Code128B pattern widths (bar/space alternating, starting with bar), indexed by
// symbol value 0..106 (106 = stop with its extra termination bar).
var code128Patterns = []string{
	"212222", "222122", "222221", "121223", "121322", "131222", "122213", "122312", "132212", "221213",
	"221312", "231212", "112232", "122132", "122231", "113222", "123122", "123221", "223211", "221132",
	"221231", "213212", "223112", "312131", "311222", "321122", "321221", "312212", "322112", "322211",
	"212123", "212321", "232121", "111323", "131123", "131321", "112313", "132113", "132311", "211313",
	"231113", "231311", "112133", "112331", "132131", "113123", "113321", "133121", "313121", "211331",
	"231131", "213113", "213311", "213131", "311123", "311321", "331121", "312113", "312311", "332111",
	"314111", "221411", "431111", "111224", "111422", "121124", "121421", "141122", "141221", "112214",
	"112412", "122114", "122411", "142112", "142211", "241211", "221114", "413111", "241112", "134111",
	"111242", "121142", "121241", "114212", "124112", "124211", "411212", "421112", "421211", "212141",
	"214121", "412121", "111143", "111341", "131141", "114113", "114311", "411113", "411311", "113141",
	"114131", "311141", "411131", "211412", "211214", "211232", "2331112",
}

// code128Symbols encodes printable ASCII 32..126 with Code128B start (104),
// checksum mod 103 and stop (106). Non-ASCII or control input is rejected by
// returning nil so labels never silently encode the wrong thing.
func code128Symbols(text string) []int {
	if text == "" {
		return nil
	}
	syms := []int{104}
	sum := 104
	for i, r := range text {
		if r < 32 || r > 126 {
			return nil
		}
		v := int(r) - 32
		syms = append(syms, v)
		sum += v * (i + 1)
	}
	syms = append(syms, sum%103, 106)
	return syms
}

func code128SVG(text string, module int, height int) string {
	syms := code128Symbols(text)
	if syms == nil {
		return ""
	}
	if module <= 0 {
		module = 2
	}
	if height <= 0 {
		height = 32
	}
	quiet := module * 10
	x := quiet
	var rects strings.Builder
	for _, sym := range syms {
		pat := code128Patterns[sym]
		bar := true
		for _, ch := range pat {
			w := int(ch-'0') * module
			if bar {
				fmt.Fprintf(&rects, `<rect x="%d" y="0" width="%d" height="%d"/>`, x, w, height)
			}
			x += w
			bar = !bar
		}
	}
	total := x + quiet
	return fmt.Sprintf(`<svg class="bc" role="img" aria-label="Code128 barcode for %s" viewBox="0 0 %d %d" preserveAspectRatio="none" xmlns="http://www.w3.org/2000/svg"><rect width="%d" height="%d" fill="#fff"/><g fill="#000">%s</g></svg>`,
		htmlEscapeAttr(text), total, height, total, height, rects.String())
}

func htmlEscapeAttr(s string) string {
	r := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}
