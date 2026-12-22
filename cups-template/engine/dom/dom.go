package dom

import (
	"fmt"
	"slices"

	"cups-template/engine/style"
)

type NodeType string

const (
	TypePage    NodeType = "Page"
	TypeColumn  NodeType = "Column"
	TypeRow     NodeType = "Row"
	TypeText    NodeType = "Text"
	TypeImage   NodeType = "Image"
	TypeDivider NodeType = "Divider"
	TypeSpacer  NodeType = "Spacer"
	TypeQRCode  NodeType = "QRCode"
	TypeBarcode NodeType = "Barcode"
)

type Node struct {
	Type     NodeType
	Style    style.Style
	Text     string
	Children []*Node
}

type Document struct {
	Root *Node

	// Warnings lists problems that did not stop the receipt, such as an unknown attribute
	// (added by the parser) or a logo that could not be loaded (added by the layout).
	// Read it after engine.Layout.
	Warnings []string
}

// Warn records a warning once, however many times it happens.
func (d *Document) Warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !slices.Contains(d.Warnings, msg) {
		d.Warnings = append(d.Warnings, msg)
	}
}

func (n *Node) IsContainer() bool {
	switch n.Type {
	case TypePage, TypeColumn, TypeRow:
		return true
	default:
		return false
	}
}
