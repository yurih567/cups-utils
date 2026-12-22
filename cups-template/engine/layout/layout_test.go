package layout_test

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cups-template/engine"
	"cups-template/engine/dom"
	"cups-template/engine/font"
	"cups-template/engine/layout"
	"cups-template/engine/parser"
)

func TestRowTextWrapsInsteadOfOverlapping(t *testing.T) {
	fonts, err := font.NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}

	xml := `
<Page width="80mm" padding="4">
  <Column>
    <Row justify="between">
      <Text size="10" weight="bold">Data: 25/07/2026 19:15</Text>
      <Text size="10" weight="bold" align="right">Pedido: A4F2</Text>
    </Row>
  </Column>
</Page>`

	doc, err := parser.Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := engine.Layout(doc, engine.Options{DPI: 203, Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}

	row := tree.Root.Children[0].Children[0]
	if len(row.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(row.Children))
	}
	left, right := row.Children[0], row.Children[1]
	contentW := row.Box.Width - row.Padding.Left - row.Padding.Right - row.Margin.Left - row.Margin.Right
	if left.Box.Width+right.Box.Width > contentW+1 {
		t.Fatalf("children overflow row: left=%.1f right=%.1f content=%.1f", left.Box.Width, right.Box.Width, contentW)
	}
	if right.Box.X < left.Box.X+left.Box.Width-0.5 {
		t.Fatalf("overlap: left ends at %.1f right starts at %.1f", left.Box.X+left.Box.Width, right.Box.X)
	}
}

func TestRowKeepsShortChildNextToWrappedText(t *testing.T) {
	fonts, err := font.NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}

	xml := `
<Page width="48mm">
  <Column>
    <Row justify="between">
      <Text size="13">Pizza Calabresa grande com borda recheada</Text>
      <Text size="13">1</Text>
    </Row>
  </Column>
</Page>`

	doc, err := parser.Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := engine.Layout(doc, engine.Options{DPI: 203, Fonts: fonts})
	if err != nil {
		t.Fatal(err)
	}

	row := tree.Root.Children[0].Children[0]
	name, quantity := row.Children[0], row.Children[1]
	if quantity.Box.Width > row.Box.Width/4 {
		t.Fatalf("quantity should keep its own width, got %.1f of %.1f", quantity.Box.Width, row.Box.Width)
	}
	if name.Box.Width < row.Box.Width*3/4 {
		t.Fatalf("name should use the rest of the row, got %.1f of %.1f", name.Box.Width, row.Box.Width)
	}
	if end := quantity.Box.X + quantity.Box.Width; end < row.Box.X+row.Box.Width-1 {
		t.Fatalf("quantity should end at the right edge: %.1f want %.1f", end, row.Box.X+row.Box.Width)
	}
	if quantity.Box.X < name.Box.X+name.Box.Width-0.5 {
		t.Fatal("quantity overlaps the name")
	}
}

// compute lays out body in a 576-dot page; dir holds the images.
func compute(t *testing.T, body, dir string) (*layout.Tree, *dom.Document, error) {
	t.Helper()
	fonts, err := font.NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := parser.Parse(strings.NewReader(`<Page width="576">` + body + `</Page>`))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := engine.Layout(doc, engine.Options{DPI: 203, Fonts: fonts, AssetBasePath: dir})
	return tree, doc, err
}

func mustCompute(t *testing.T, body string) *layout.Node {
	t.Helper()
	tree, _, err := compute(t, body, "")
	if err != nil {
		t.Fatal(err)
	}
	return tree.Root
}

// writeLogo creates logo.png with the given size and returns its folder.
func writeLogo(t *testing.T, w, h int) string {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "logo.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func assertInsidePage(t *testing.T, n *layout.Node, pageWidth float64) {
	t.Helper()
	if n.Box.X < -0.1 || n.Box.X+n.Box.Width > pageWidth+0.1 {
		t.Errorf("<%s> goes from %.1f to %.1f in a page of %.1f", n.DOM.Type, n.Box.X, n.Box.X+n.Box.Width, pageWidth)
	}
	for i, child := range n.Children {
		assertInsidePage(t, child, pageWidth)
		if n.DOM.Type == dom.TypeRow && i > 0 {
			if prev := n.Children[i-1]; child.Box.X < prev.Box.X+prev.Box.Width-0.1 {
				t.Errorf("<%s> %d overlaps the previous one", child.DOM.Type, i)
			}
		}
	}
}

func TestTextLineBreaksTakeHeight(t *testing.T) {
	one := mustCompute(t, "<Text>Linha</Text>").Children[0].Box.Height

	cases := []struct {
		name, body, want string
	}{
		{"short", "<Text>Linha 1\nLinha 2\nLinha 3</Text>", "Linha 1\nLinha 2\nLinha 3"},
		{"indented", "<Text>\n      Linha 1\n      Linha 2\n    </Text>", "Linha 1\nLinha 2"},
		{"xml indentation only", "<Text>\n      Linha 1\n    </Text>", "Linha 1"},
		{"blank line", "<Text>a\n\nb</Text>", "a\n\nb"},
		{"carriage return", "<Text>a&#13;&#10;b&#13;c</Text>", "a\nb\nc"},
	}
	for _, tc := range cases {
		page := mustCompute(t, tc.body+"<Text>Depois</Text>")
		text, after := page.Children[0], page.Children[1]
		if text.Text != tc.want {
			t.Errorf("%s: text %q, want %q", tc.name, text.Text, tc.want)
		}
		lines := float64(strings.Count(tc.want, "\n") + 1)
		if text.Box.Height != lines*one || after.Box.Y < text.Box.Y+lines*one {
			t.Errorf("%s: height %.1f and next at %.1f, want %.0f lines of %.1f", tc.name, text.Box.Height, after.Box.Y, lines, one)
		}
	}
}

func TestWrappedTextKeepsLineBreaks(t *testing.T) {
	body := "<Text>Obs:\nEntregar no portão dos fundos, tocar a campainha duas vezes e aguardar o porteiro\nSem cebola</Text>"
	lines := strings.Split(mustCompute(t, body).Children[0].Text, "\n")
	if len(lines) < 4 || lines[0] != "Obs:" || lines[len(lines)-1] != "Sem cebola" {
		t.Fatalf("got %q", lines)
	}

	// In a full row the text is measured twice: wrapping must not create extra breaks.
	row := mustCompute(t, "<Row><Text>um dois três quatro cinco seis sete oito nove dez onze doze treze\nfim</Text><Text>10,00</Text></Row>").Children[0]
	lines = strings.Split(row.Children[0].Text, "\n")
	if lines[len(lines)-1] != "fim" || row.Children[1].Text != "10,00" {
		t.Fatalf("got %q and %q", lines, row.Children[1].Text)
	}
}

func TestNothingIsWiderThanThePage(t *testing.T) {
	dir := writeLogo(t, 1200, 600)
	for _, body := range []string{
		`<Image src="logo.png"/>`,
		`<Image src="logo.png" width="1200"/>`,
		`<Image src="logo.png" width="100%" padding="10" margin="5"/>`,
		`<Column width="2000"><Text>Pedido</Text></Column>`,
		`<Column width="100%" padding="10"><Text width="900">Pedido</Text></Column>`,
		`<QRCode data="x" width="900"/>`,
		`<Barcode data="1" width="900"/>`,
		`<Spacer width="900"/>`,
		`<Row><Text width="400">um dois</Text><Text width="400">três</Text></Row>`,
		`<Row gap="4"><Image src="logo.png" width="500"/><Text>Hamburgueria do Centro</Text></Row>`,
		`<Row gap="4"><Image src="logo.png"/><Text>Hamburgueria do Centro</Text></Row>`,
		`<Row><Text width="500">Nome</Text><Text width="50%">Meio</Text><Text>10,00</Text></Row>`,
		`<Row gap="900"><Text>a</Text><Text>b</Text></Row>`,
		`<Row justify="between" gap="10"><Text width="50%">a</Text><Text width="50%">b</Text></Row>`,
		`<Column padding="600"><Text>Pedido</Text></Column>`,
	} {
		tree, _, err := compute(t, body, dir)
		if err != nil {
			t.Errorf("%s: %v", body, err)
			continue
		}
		before := t.Failed()
		assertInsidePage(t, tree.Root, 576)
		if t.Failed() && !before {
			t.Errorf("in %s", body)
		}
	}
}

func TestLimitedImageKeepsProportion(t *testing.T) {
	dir := writeLogo(t, 1200, 600)
	for body, ratio := range map[string]float64{
		`<Image src="logo.png"/>`:                          2,
		`<Image src="logo.png" width="1200"/>`:             2,
		`<Image src="logo.png" width="900" height="300"/>`: 3,
	} {
		tree, _, err := compute(t, body, dir)
		if err != nil {
			t.Fatal(err)
		}
		box := tree.Root.Children[0].ContentBox()
		if math.Abs(box.Width-536) > 0.1 || math.Abs(box.Width/box.Height-ratio) > 0.01 {
			t.Errorf("%s: %.1fx%.1f", body, box.Width, box.Height)
		}
	}
	qr := mustCompute(t, `<QRCode data="x" width="900"/>`).Children[0].Box
	if qr.Width != qr.Height {
		t.Errorf("QR code must stay square: %.1fx%.1f", qr.Width, qr.Height)
	}
}

func TestRowPercentRefersToTheWholeRow(t *testing.T) {
	row := mustCompute(t, `<Row gap="4"><Text width="60%">Pizza</Text><Text width="30%">2x</Text><Text>10,00 abc</Text></Row>`).Children[0]
	first, second, price := row.Children[0], row.Children[1], row.Children[2]

	// "10,00" needs a little more than the 10% left, so only that difference is taken.
	if got := (second.Box.X - row.Box.X) / row.Box.Width; got < 0.55 || got > 0.62 {
		t.Errorf("second child starts at %.0f%% of the row, want about 60%%", got*100)
	}
	if ratio := second.Box.Width / row.Box.Width; ratio < 0.25 || ratio > 0.30 {
		t.Errorf("second child uses %.0f%% of the row, want about 30%%", ratio*100)
	}
	if first.Text != "Pizza" || second.Text != "2x" || price.Text != "10,00\nabc" {
		t.Errorf("words must not break: %q %q %q", first.Text, second.Text, price.Text)
	}
	assertInsidePage(t, row, 576)

	// When everything fits the percentages are exact, whatever the siblings are.
	row = mustCompute(t, `<Row><Text width="50">1x</Text><Text width="50%">Pizza</Text><Text>10,00</Text></Row>`).Children[0]
	if got := row.Children[1].Box.Width; math.Abs(got-row.Box.Width/2) > 0.1 {
		t.Errorf("50%% of a row of %.1f is %.1f", row.Box.Width, got)
	}

	// 100% beside a fixed child means the rest of the row.
	row = mustCompute(t, `<Row><Text width="100">1x</Text><Text width="100%">Pizza</Text></Row>`).Children[0]
	if a, b := row.Children[0].Box.Width, row.Children[1].Box.Width; a != 100 || math.Abs(b-(row.Box.Width-100)) > 0.1 {
		t.Errorf("widths %.1f and %.1f in a row of %.1f", a, b, row.Box.Width)
	}
}

func TestAbsurdSizesAreLimited(t *testing.T) {
	for _, body := range []string{
		`<Spacer height="1e9"/>`, `<Text size="1e9">a</Text>`, `<Divider border="1e9"/>`,
		`<Text padding="1e9">a</Text>`, `<Column width="1e12mm"/>`, `<Text margin="-1e9">a</Text>`,
	} {
		tree, doc, err := compute(t, body, "")
		if err != nil {
			t.Errorf("%s: %v", body, err)
			continue
		}
		if len(doc.Warnings) == 0 {
			t.Errorf("%s: want a warning", body)
		}
		if b := tree.Root.Box; b.Width > 576 || b.Height > 20000 {
			t.Errorf("%s: page of %.0fx%.0f", body, b.Width, b.Height)
		}
	}

	if _, _, err := compute(t, strings.Repeat(`<Spacer height="8000"/>`, 20), ""); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("giant page: got %v", err)
	}
	nested := strings.Repeat(`<Column margin="-900%">`, 30) + "<Text>a</Text>" + strings.Repeat("</Column>", 30)
	if tree, _, err := compute(t, nested, ""); err == nil && tree.Root.Children[0].Box.Width > 576*4 {
		t.Errorf("nested negative margins: %.0f", tree.Root.Children[0].Box.Width)
	}
}

func TestReceiptPrintsWithoutItsLogo(t *testing.T) {
	want := mustCompute(t, `<Column gap="10"><Text>Pedido</Text></Column>`).Box.Height
	for _, src := range []string{
		"nao-existe.png", "", "http://127.0.0.1:1/logo.png?token=segredo", "data:image/png;base64,AAAA", "data:invalido",
	} {
		img := `<Image src="` + src + `" width="200" height="200"/>`
		tree, doc, err := compute(t, `<Column gap="10">`+img+`<Text>Pedido</Text>`+img+`</Column>`, t.TempDir())
		if err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if tree.Root.Box.Height != want {
			t.Errorf("%q: height %.1f, want %.1f", src, tree.Root.Box.Height, want)
		}
		if len(doc.Warnings) != 1 || strings.Contains(doc.Warnings[0], "segredo") {
			t.Errorf("%q: warnings %q", src, doc.Warnings)
		}
	}
}
