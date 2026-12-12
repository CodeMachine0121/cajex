package tui

import (
	"strings"

	"github.com/skip2/go-qrcode"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// QRCodeVo is a QR code (lowest error correction, so the smallest matrix, with its quiet zone) a terminal draws two
// matrix rows per text row with half blocks.
type QRCodeVo struct {
	modules [][]bool
}

// NewQRCodeVo encodes payload as a QR code.
func NewQRCodeVo(payload string) (QRCodeVo, error) {
	code, err := qrcode.New(payload, qrcode.Low)
	if err != nil {
		return QRCodeVo{}, err
	}
	return QRCodeVo{modules: code.Bitmap()}, nil
}

// renderPairingQR is the lines the pop-up shows under the pairing code: a blank line and the QR code of payload centred
// in the pop-up's inner width, or a muted hint when the pop-up (paneLines lines before the code) plus the code does not
// fit the page height or the pop-up's width.
func (m *Model) renderPairingQR(payload string, paneLines, inner, pageHeight int) []string {
	const borders = 2
	qr, err := NewQRCodeVo(payload)
	if err != nil {
		return []string{"", " " + canvas.StyleMuted.Render("QR code unavailable")}
	}
	if paneLines+borders+1+qr.Height() > pageHeight || qr.Width() > inner {
		return []string{"", " " + canvas.StyleMuted.Render("enlarge terminal to show QR code")}
	}
	indent := strings.Repeat(" ", (inner-qr.Width())/2)
	lines := []string{""}
	for _, row := range qr.Lines() {
		lines = append(lines, indent+row)
	}
	return lines
}

// Width is the code's width in terminal cells.
func (q QRCodeVo) Width() int { return len(q.modules) }

// Height is the code's height in terminal rows.
func (q QRCodeVo) Height() int { return (len(q.modules) + 1) / 2 }

// Lines draws the code black on white: " " is two light modules, "▀" a dark one over a light one, "▄" a light one over a
// dark one and "█" two dark ones.
func (q QRCodeVo) Lines() []string {
	lines := make([]string, 0, q.Height())
	for top := 0; top < len(q.modules); top += 2 {
		var row strings.Builder
		for column := range q.modules[top] {
			upper := q.modules[top][column]
			lower := top+1 < len(q.modules) && q.modules[top+1][column]
			switch {
			case upper && lower:
				row.WriteString("█")
			case upper:
				row.WriteString("▀")
			case lower:
				row.WriteString("▄")
			default:
				row.WriteString(" ")
			}
		}
		lines = append(lines, canvas.StyleQRCode.Render(row.String()))
	}
	return lines
}
