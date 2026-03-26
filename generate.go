package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/tiff"
)

const (
	chkW = 1800 // 6" at 300 DPI
	chkH = 825  // 2.75" at 300 DPI
)

var (
	paperColor = color.RGBA{250, 247, 238, 255}
	ink        = color.RGBA{0, 0, 0, 255}
	gray       = color.RGBA{100, 100, 100, 255}
	lineGray   = color.RGBA{150, 150, 150, 255}
	borderGray = color.RGBA{190, 190, 190, 255}
)

// GenerateX9 creates check images from scratch based on the config
// and wraps them into a valid X9.37 file.
func GenerateX9(fields CheckFields, outputPath string) error {
	if len(fields.Routing) != 9 {
		return fmt.Errorf("routing must be exactly 9 digits, got %d", len(fields.Routing))
	}

	frontData, err := generateFrontCheck(fields)
	if err != nil {
		return fmt.Errorf("generate front image: %w", err)
	}
	backData, err := generateBackCheck()
	if err != nil {
		return fmt.Errorf("generate back image: %w", err)
	}

	meta := CheckMetadata{
		Routing: fields.Routing,
		Account: fields.Account,
		Amount:  fields.Amount,
	}
	return createX9FromData(frontData, backData, meta, outputPath)
}

func generateFrontCheck(f CheckFields) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, chkW, chkH))

	// Paper background
	draw.Draw(img, img.Bounds(), image.NewUniform(paperColor), image.Point{}, draw.Src)

	// White MICR band at bottom
	micrBand := image.Rect(0, 720, chkW, chkH)
	draw.Draw(img, micrBand, image.White, image.Point{}, draw.Src)

	hLine(img, 0, chkW, 720, lineGray)       // MICR separator
	rectStroke(img, img.Bounds(), borderGray) // outer border

	bold38, _ := mkFont(gobold.TTF, 38)
	bold26, _ := mkFont(gobold.TTF, 26)
	bold24, _ := mkFont(gobold.TTF, 24)
	reg24, _ := mkFont(goregular.TTF, 24)
	reg20, _ := mkFont(goregular.TTF, 20)
	reg16, _ := mkFont(goregular.TTF, 16)
	reg14, _ := mkFont(goregular.TTF, 14)
	mono30, _ := mkFont(gomonobold.TTF, 30)

	// ── Name & Address (top-left) ──
	putText(img, bold38, 24, 46, f.Name, ink)
	for i, line := range f.Address {
		putText(img, reg20, 24, 78+i*26, line, ink)
	}

	// ── Check Number (top-right) ──
	putText(img, bold38, 1660, 46, f.CheckNumber, ink)

	// ── Date ──
	dateStr := f.Date
	if dateStr == "" {
		dateStr = time.Now().Format("01/02/2006")
	}
	putText(img, reg14, 1100, 100, "DATE", gray)
	hLine(img, 1160, 1560, 106, lineGray)
	putText(img, reg24, 1175, 100, dateStr, ink)

	// ── PAY TO THE ORDER OF ──
	putText(img, reg14, 24, 186, "PAY TO", gray)
	putText(img, reg14, 24, 202, "THE ORDER OF", gray)
	putText(img, reg24, 190, 198, f.PayTo, ink)
	hLine(img, 188, 1350, 206, lineGray)

	// ── Amount Box ──
	amtStr := fmt.Sprintf("$ %s", fmtDollars(f.Amount))
	rectStroke(img, image.Rect(1370, 176, 1760, 216), ink)
	putText(img, bold24, 1385, 208, amtStr, ink)

	// ── Amount in Words ──
	words := f.AmountWords
	if words == "" {
		words = "***"
	}
	putText(img, reg20, 24, 268, words, ink)
	putText(img, reg16, 1580, 268, "DOLLARS", gray)
	hLine(img, 22, 1760, 276, lineGray)

	// ── Bank Name & Address ──
	putText(img, bold26, 280, 440, f.BankName, ink)
	for i, line := range f.BankAddress {
		putText(img, reg20, 300, 470+i*26, line, ink)
	}

	// ── Memo ──
	putText(img, reg14, 24, 650, "MEMO", gray)
	putText(img, reg20, 105, 650, f.Memo, ink)
	hLine(img, 95, 700, 658, lineGray)

	// ── Signature Line ──
	hLine(img, 960, 1740, 658, lineGray)

	// ── MICR Line ──
	micr := fmt.Sprintf("%s    %s    %s", f.Routing, f.Account, f.CheckNumber)
	putText(img, mono30, 70, 782, micr, ink)

	var buf bytes.Buffer
	if err := tiff.Encode(&buf, img, &tiff.Options{Compression: tiff.Deflate}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func generateBackCheck() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, chkW, chkH))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	rectStroke(img, img.Bounds(), borderGray)

	bold20, _ := mkFont(gobold.TTF, 20)
	reg16, _ := mkFont(goregular.TTF, 16)

	putText(img, bold20, 30, 60, "ENDORSE HERE", gray)
	for i := 0; i < 3; i++ {
		hLine(img, 30, 800, 100+i*60, lineGray)
	}

	hLine(img, 30, 1760, 380, ink)
	putText(img, reg16, 380, 410, "DO NOT WRITE, STAMP, OR SIGN BELOW THIS LINE", gray)

	var buf bytes.Buffer
	if err := tiff.Encode(&buf, img, &tiff.Options{Compression: tiff.Deflate}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ── Drawing helpers ──

func mkFont(ttf []byte, sizePx float64) (font.Face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size: sizePx, DPI: 72, Hinting: font.HintingFull,
	})
}

func putText(dst *image.RGBA, face font.Face, x, y int, s string, c color.Color) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.I(x), Y: fixed.I(y)},
	}
	d.DrawString(s)
}

func hLine(dst *image.RGBA, x1, x2, y int, c color.Color) {
	for x := x1; x <= x2; x++ {
		dst.Set(x, y, c)
	}
}

func rectStroke(dst *image.RGBA, r image.Rectangle, c color.Color) {
	for x := r.Min.X; x < r.Max.X; x++ {
		dst.Set(x, r.Min.Y, c)
		dst.Set(x, r.Max.Y-1, c)
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		dst.Set(r.Min.X, y, c)
		dst.Set(r.Max.X-1, y, c)
	}
}

func fmtDollars(cents int) string {
	d, r := cents/100, cents%100
	s := fmt.Sprintf("%d", d)
	// Insert commas
	n := len(s)
	if n > 3 {
		out := make([]byte, 0, n+(n-1)/3)
		for i, c := range s {
			if i > 0 && (n-i)%3 == 0 {
				out = append(out, ',')
			}
			out = append(out, byte(c))
		}
		s = string(out)
	}
	return fmt.Sprintf("%s.%02d", s, r)
}
