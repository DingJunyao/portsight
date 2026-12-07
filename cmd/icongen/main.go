// icongen 生成 portsight 的应用图标资产（PNG / ICO / ICNS），纯标准库、确定性绘制。
//
// 图形设计（单位空间 [-1,1]，1 = 半边长）：深蓝渐变圆角底板 + 青色准星环 +
// 白色四向刻度与圆心——「准星看端口」意象。所有几何用有向距离场判定，
// 高倍超采样后盒式下采样抗锯齿，任意尺寸输出一致的视觉密度。
//
// 用法: go run ./cmd/icongen [-out assets] [-preview <dir>]
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// ss 每边超采样倍数：每个输出像素在 ss×ss 子样本上取平均，抗锯齿来源。
const ss = 4

// 设计常量（单位空间）与调色板。
const (
	tileRadius = 0.448 // 底板圆角（≈22.4% 边长，iOS 风格观感）
	ringR      = 0.53  // 准星环半径
	ringW      = 0.16  // 准星环宽
	tickFrom   = 0.66  // 刻度内端
	tickTo     = 0.88  // 刻度外端
	tickW      = 0.16  // 刻度宽
	dotR       = 0.17  // 圆心半径
)

var (
	tileTop    = rgb(0x0B, 0x15, 0x31) // 底板渐变顶端
	tileBottom = rgb(0x1E, 0x3A, 0x6E) // 底板渐变底端
	ringColor  = rgb(0x38, 0xBD, 0xF8) // 青色准星环
	white      = rgb(0xF8, 0xFA, 0xFC) // 刻度与圆心
)

func rgb(r, g, b byte) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: 0xFF} }

func main() {
	out := flag.String("out", "assets", "资产输出目录（icon.png / icon_256.png / icon.ico / icon.icns）")
	preview := flag.String("preview", "", "可选：各尺寸 PNG 预览输出目录")
	flag.Parse()
	if err := run(*out, *preview); err != nil {
		fmt.Fprintln(os.Stderr, "icongen:", err)
		os.Exit(1)
	}
}

func run(out, preview string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := writePNG(filepath.Join(out, "icon.png"), render(512)); err != nil {
		return err
	}
	if err := writePNG(filepath.Join(out, "icon_256.png"), render(256)); err != nil {
		return err
	}
	if err := writeICO(filepath.Join(out, "icon.ico")); err != nil {
		return err
	}
	if err := writeICNS(filepath.Join(out, "icon.icns")); err != nil {
		return err
	}
	fmt.Println("written assets in", out)
	for _, s := range []int{16, 24, 32, 48, 64, 128, 256, 512} {
		if err := writePNG(filepath.Join(out, fmt.Sprintf("icon_%03d.png", s)), render(s)); err != nil {
			return err
		}
	}
	if preview != "" {
		if err := os.MkdirAll(preview, 0o755); err != nil {
			return err
		}
		for _, s := range []int{16, 24, 32, 48, 64, 128, 256, 512} {
			if err := writePNG(filepath.Join(preview, fmt.Sprintf("icon_%03d.png", s)), render(s)); err != nil {
				return err
			}
		}
		fmt.Println("written previews in", preview)
	}
	return nil
}

// render 绘制 size×size 图标：内部按 ss 倍超采样，盒式下采样输出。
func render(size int) *image.NRGBA {
	hi := size * ss
	buf := make([]float64, hi*hi*4)
	for py := 0; py < hi; py++ {
		for px := 0; px < hi; px++ {
			// 像素中心 → 单位坐标，v 向上为正
			u := (float64(px)+0.5)/float64(hi)*2 - 1
			v := 1 - (float64(py)+0.5)/float64(hi)*2
			r, g, b, a := sample(u, v)
			i := (py*hi + px) * 4
			buf[i], buf[i+1], buf[i+2], buf[i+3] = r, g, b, a
		}
	}
	// ss×ss 盒式下采样（直线平均即可：样本无偏覆盖）
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	n := float64(ss * ss)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var r, g, b, a float64
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					i := ((y*ss+dy)*hi + x*ss + dx) * 4
					r, g, b, a = r+buf[i], g+buf[i+1], b+buf[i+2], a+buf[i+3]
				}
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: byte(math.Round(r / n)),
				G: byte(math.Round(g / n)),
				B: byte(math.Round(b / n)),
				A: byte(math.Round(a / n)),
			})
		}
	}
	return img
}

// sample 单位坐标取色：底板渐变打底，准星环上青色，刻度与圆心上白色。
// 返回值均为 [0,255] 浮点（非预乘）。
func sample(u, v float64) (r, g, b, a float64) {
	aTile := cov(sdRoundBox(u, v, 1.0, tileRadius))
	if aTile <= 0 {
		return 0, 0, 0, 0
	}
	// 垂直渐变：v=+1（顶）→ tileTop
	t := (1 - v) / 2
	r = lerp(float64(tileTop.R), float64(tileBottom.R), t)
	g = lerp(float64(tileTop.G), float64(tileBottom.G), t)
	b = lerp(float64(tileTop.B), float64(tileBottom.B), t)
	if aRing := cov(ringSD(u, v)); aRing > 0 {
		r = lerp(r, float64(ringColor.R), aRing)
		g = lerp(g, float64(ringColor.G), aRing)
		b = lerp(b, float64(ringColor.B), aRing)
	}
	aWhite := math.Max(cov(ticksSD(u, v)), cov(math.Hypot(u, v)-dotR))
	if aWhite > 0 {
		r = lerp(r, float64(white.R), aWhite)
		g = lerp(g, float64(white.G), aWhite)
		b = lerp(b, float64(white.B), aWhite)
	}
	return r, g, b, aTile * 255
}

// cov 有向距离 → 覆盖率（s>0 空白，s<=0 实心；超采样下二值化即可）。
func cov(s float64) float64 {
	if s <= 0 {
		return 1
	}
	return 0
}

func sdRoundBox(x, y, b, radius float64) float64 {
	qx := math.Abs(x) - (b - radius)
	qy := math.Abs(y) - (b - radius)
	ax, ay := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(ax, ay) + math.Min(math.Max(qx, qy), 0) - radius
}

// ringSD 准星环：到「半径 ringR 的圆」的距离减去半宽。
func ringSD(u, v float64) float64 {
	return math.Abs(math.Hypot(u, v)-ringR) - ringW/2
}

// ticksSD 四向刻度：正交两轴上的圆头线段（(u,v) 与其 90° 旋转取最近）。
func ticksSD(u, v float64) float64 {
	d := segSD(u, v)
	// 旋转 90°：点 (u,v) 的其余三个方向等价于对 (u,v)/(v,-u) 的轮换
	d = math.Min(d, segSD(v, -u))
	return d - tickW/2
}

// segSD 北向刻度（(0,tickFrom)-(0,tickTo)）的距离。
func segSD(u, v float64) float64 {
	t := clamp(v, tickFrom, tickTo)
	return math.Hypot(u, v-t)
}

func clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func pngBytes(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ico 尺寸分档：≤48 走 BMP 帧（兼容最老的 Explorer 视图），≥64 直接内嵌 PNG。
var (
	icoBMP = []int{16, 24, 32, 48}
	icoPNG = []int{64, 128, 256}
)

// writeICO 写 Windows .ico：ICONDIR + 目录项 + 各尺寸帧。
func writeICO(path string) error {
	type entry struct {
		size int
		data []byte
	}
	var entries []entry
	for _, s := range icoBMP {
		entries = append(entries, entry{s, bmpFrame(render(s))})
	}
	for _, s := range icoPNG {
		b, err := pngBytes(render(s))
		if err != nil {
			return err
		}
		entries = append(entries, entry{s, b})
	}

	var buf bytes.Buffer
	header := make([]byte, 6)
	binary.LittleEndian.PutUint16(header[0:], 0) // reserved
	binary.LittleEndian.PutUint16(header[2:], 1) // type = icon
	binary.LittleEndian.PutUint16(header[4:], uint16(len(entries)))
	buf.Write(header)

	offset := 6 + 16*len(entries)
	for _, e := range entries {
		dir := make([]byte, 16)
		w := byte(e.size)
		if e.size >= 256 {
			w = 0 // 256 记作 0
		}
		dir[0], dir[1] = w, w                      // width / height
		dir[2], dir[3] = 0, 0                      // palette / reserved
		binary.LittleEndian.PutUint16(dir[4:], 1)  // planes
		binary.LittleEndian.PutUint16(dir[6:], 32) // bpp
		binary.LittleEndian.PutUint32(dir[8:], uint32(len(e.data)))
		binary.LittleEndian.PutUint32(dir[12:], uint32(offset))
		buf.Write(dir)
		offset += len(e.data)
	}
	for _, e := range entries {
		buf.Write(e.data)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// bmpFrame ICO 的 32bpp BMP 帧：BITMAPINFOHEADER(40) + 自底向上 BGRA 像素 + 全零 AND 掩码。
func bmpFrame(img *image.NRGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	dib := make([]byte, 40)
	binary.LittleEndian.PutUint32(dib[0:], 40)          // biSize
	binary.LittleEndian.PutUint32(dib[4:], uint32(w))   // biWidth
	binary.LittleEndian.PutUint32(dib[8:], uint32(h*2)) // biHeight = 像素高 + 掩码高
	binary.LittleEndian.PutUint16(dib[12:], 1)          // biPlanes
	binary.LittleEndian.PutUint16(dib[14:], 32)         // biBitCount

	xor := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		row := h - 1 - y // 自底向上
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			i := (row*w + x) * 4
			xor[i], xor[i+1], xor[i+2], xor[i+3] = c.B, c.G, c.R, c.A
		}
	}
	// AND 掩码：有 alpha 通道时置 0（不透明判定交给 alpha），行宽按 32 位对齐
	maskRow := ((w + 31) / 32) * 4
	mask := make([]byte, maskRow*h)

	return concat(dib, xor, mask)
}

func concat(parts ...[]byte) []byte {
	var n int
	for _, p := range parts {
		n += len(p)
	}
	out := make([]byte, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// icns 各块：macOS iconset 的 PNG 条目，标签 = 尺寸档位。
var icnsChunks = []struct {
	tag  string
	size int
}{
	{"ic07", 128},  // 16pt @1x
	{"ic08", 256},  // 32pt @1x
	{"ic09", 512},  // 32pt @2x
	{"ic10", 1024}, // 16pt @10x（Apple 命名即如此，Retina 大图）
}

// writeICNS 写 macOS .icns：'icns' 头 + 各 'icNN' PNG 块。
func writeICNS(path string) error {
	var buf bytes.Buffer
	buf.WriteString("icns")
	total := 8
	var chunks [][]byte
	for _, c := range icnsChunks {
		b, err := pngBytes(render(c.size))
		if err != nil {
			return err
		}
		body := make([]byte, 8, 8+len(b))
		copy(body, c.tag)
		binary.BigEndian.PutUint32(body[4:], uint32(8+len(b)))
		chunks = append(chunks, append(body, b...))
		total += 8 + len(b)
	}
	head := make([]byte, 8)
	copy(head, "icns")
	binary.BigEndian.PutUint32(head[4:], uint32(total))
	buf.Reset()
	buf.Write(head)
	for _, c := range chunks {
		buf.Write(c)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
