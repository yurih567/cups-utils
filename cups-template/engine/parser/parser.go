package parser

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"

	"cups-template/engine/dom"
	"cups-template/engine/style"
)

func ParseFile(path string) (*dom.Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

func Parse(r io.Reader) (*dom.Document, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.CharsetReader = charsetReader

	doc := &dom.Document{}
	seen := map[string]bool{}
	var root *dom.Node
	var stack []*dom.Node

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("xml parse error: %w", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			line, _ := dec.InputPos()
			node, warnings, err := elementToNode(t)
			if err != nil {
				return nil, err
			}
			for _, w := range warnings {
				// The same typo usually repeats on every item: report the first line only.
				msg := fmt.Sprintf("<%s>: %s", node.Type, w)
				if !seen[msg] {
					seen[msg] = true
					doc.Warn("line %d: %s", line, msg)
				}
			}
			if len(stack) == 0 {
				root = node
			} else {
				parent := stack[len(stack)-1]
				if !parent.IsContainer() {
					return nil, childError(line, parent.Type, node.Type)
				}
				parent.Children = append(parent.Children, node)
			}
			stack = append(stack, node)

		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("unexpected closing tag </%s>", t.Name.Local)
			}
			node := stack[len(stack)-1]
			node.Text = strings.TrimSpace(node.Text)
			stack = stack[:len(stack)-1]

		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			cur := stack[len(stack)-1]
			switch cur.Type {
			case dom.TypeText, dom.TypeQRCode, dom.TypeBarcode:
				// Trimmed when the element closes, so line breaks survive comments and CDATA.
				cur.Text = joinText(cur.Text, string(t))
				continue
			}

			text := strings.TrimSpace(string(t))
			if text == "" {
				continue
			}
			if !cur.IsContainer() {
				line, _ := dec.InputPos()
				return nil, fmt.Errorf("line %d: <%s> cannot contain text: use a separate <Text>", line, cur.Type)
			}
			cur.Children = append(cur.Children, &dom.Node{
				Type:  dom.TypeText,
				Style: style.Default(),
				Text:  text,
			})
		}
	}

	if root == nil {
		return nil, fmt.Errorf("empty template")
	}
	if root.Type != dom.TypePage {
		return nil, fmt.Errorf("root element must be <Page>, got <%s>", root.Type)
	}

	doc.Root = root
	return doc, nil
}

// joinText appends the text that follows a comment or a CDATA section, separating both parts
// with a space when the template has none.
func joinText(a, b string) string {
	if a == "" || b == "" || strings.TrimRight(a, " \t\r\n") != a || strings.TrimLeft(b, " \t\r\n") != b {
		return a + b
	}
	return a + " " + b
}

func childError(line int, parent, child dom.NodeType) error {
	if parent == dom.TypeText && child == dom.TypeText {
		return fmt.Errorf("line %d: <Text> cannot contain another <Text>: use a <Row> with one <Text> for each part", line)
	}
	return fmt.Errorf("line %d: <%s> cannot contain <%s>: only Page, Column and Row accept children", line, parent, child)
}

func elementToNode(el xml.StartElement) (*dom.Node, []string, error) {
	typ, err := parseType(el.Name.Local)
	if err != nil {
		return nil, nil, err
	}

	attrs := make(map[string]string, len(el.Attr))
	for _, a := range el.Attr {
		if a.Name.Local == "xmlns" || a.Name.Space == "xmlns" || a.Name.Space == "xml" ||
			a.Name.Local == "schemaLocation" || a.Name.Local == "noNamespaceSchemaLocation" {
			continue
		}
		attrs[a.Name.Local] = a.Value
	}

	st, warnings, err := style.ParseAttrs(attrs)
	if err != nil {
		return nil, nil, fmt.Errorf("<%s>: %w", typ, err)
	}

	return &dom.Node{
		Type:  typ,
		Style: st,
	}, warnings, nil
}

func parseType(name string) (dom.NodeType, error) {
	switch name {
	case "Page":
		return dom.TypePage, nil
	case "Column":
		return dom.TypeColumn, nil
	case "Row":
		return dom.TypeRow, nil
	case "Text":
		return dom.TypeText, nil
	case "Image":
		return dom.TypeImage, nil
	case "Divider", "Divisor":
		return dom.TypeDivider, nil
	case "Spacer":
		return dom.TypeSpacer, nil
	case "QRCode":
		return dom.TypeQRCode, nil
	case "Barcode":
		return dom.TypeBarcode, nil
	default:
		return "", fmt.Errorf("unknown component <%s>", name)
	}
}
