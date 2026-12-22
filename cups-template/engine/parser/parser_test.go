package parser

import (
	"strings"
	"testing"
	"testing/iotest"

	"cups-template/engine/dom"
)

func parse(t *testing.T, xml string) *dom.Document {
	t.Helper()
	doc, err := Parse(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestTextKeepsContentLineBreaks(t *testing.T) {
	cases := map[string]string{
		"<Text>\n    a\n    b\n  </Text>":          "a\n    b",
		"<Text>a<!-- x -->b</Text>":                "a b",
		"<Text>a\n<![CDATA[b & c]]></Text>":        "a\nb & c",
		"<Text>\n  <![CDATA[só isto]]>\n  </Text>": "só isto",
	}
	for in, want := range cases {
		if got := parse(t, "<Page>"+in+"</Page>").Root.Children[0].Text; got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestChildInsideLeafIsAnError(t *testing.T) {
	for _, in := range []string{
		`<Text>Total <Text weight="bold">50,00</Text></Text>`,
		`<Image src="a.png"><Text>x</Text></Image>`,
		`<Divider><Spacer/></Divider>`,
		`<Spacer>texto</Spacer>`,
	} {
		_, err := Parse(strings.NewReader("<Page>\n" + in + "</Page>"))
		if err == nil {
			t.Errorf("%s: want an error", in)
		} else if !strings.Contains(err.Error(), "cannot contain") || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%s: unclear error: %v", in, err)
		}
	}
}

func TestCodeContentBecomesItsData(t *testing.T) {
	qr := parse(t, "<Page><QRCode> https://x.br </QRCode></Page>").Root.Children[0]
	if qr.Text != "https://x.br" || len(qr.Children) != 0 {
		t.Fatalf("got text %q and %d children", qr.Text, len(qr.Children))
	}
}

func TestUnknownAttributesAreWarnings(t *testing.T) {
	doc := parse(t, `<Page xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:noNamespaceSchemaLocation="x.xsd">
<Text sise="30" size="11">a</Text>
<Text sise="30" weigth="">b</Text>
<Text rotate="90">c</Text>
<Text rotate="0">d</Text>
</Page>`)
	if len(doc.Warnings) != 3 {
		t.Fatalf("want 3 warnings, got %q", doc.Warnings)
	}
	for i, want := range []string{`line 2: <Text>: unknown attribute "sise"`, `"weigth"`, "rotate"} {
		if !strings.Contains(doc.Warnings[i], want) {
			t.Errorf("warning %d = %q, want %q", i, doc.Warnings[i], want)
		}
	}
	if got := doc.Root.Children[0].Style.FontSize.Value; got != 11 {
		t.Errorf("known attributes must still apply, size = %v", got)
	}
}

func TestNonFiniteAttributes(t *testing.T) {
	for _, attr := range []string{`height="Inf"`, `size="NaN"`, `padding="1 Inf"`, `opacity="NaN"`, `rotate="Inf"`} {
		if _, err := Parse(strings.NewReader(`<Page><Text ` + attr + `>x</Text></Page>`)); err == nil {
			t.Errorf("%s: want an error", attr)
		}
	}
}

func TestLegacyEncodings(t *testing.T) {
	for _, enc := range []string{"ISO-8859-1", "iso-8859-1", "windows-1252", "Windows-1252"} {
		in := `<?xml version="1.0" encoding="` + enc + `"?><Page><Text>P` + "\xe3o \x80 5 \x96 A\xe7\xe3o</Text></Page>"
		// One byte at a time also exercises characters split between reads.
		doc, err := Parse(iotest.OneByteReader(strings.NewReader(in)))
		if err != nil {
			t.Fatalf("%s: %v", enc, err)
		}
		if got, want := doc.Root.Children[0].Text, "Pão € 5 – Ação"; got != want {
			t.Errorf("%s: got %q, want %q", enc, got, want)
		}
	}
	_, err := Parse(strings.NewReader(`<?xml version="1.0" encoding="EBCDIC"?><Page/>`))
	if err == nil || !strings.Contains(err.Error(), "unsupported encoding") {
		t.Errorf("unknown encoding: got %v", err)
	}
}
