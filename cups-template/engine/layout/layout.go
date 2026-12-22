package layout

import (
	"errors"
	"fmt"
	"image"
	"math"
	"net/url"
	"strings"

	"cups-template/engine/dom"
	"cups-template/engine/font"
	imagecodec "cups-template/engine/image"
	"cups-template/engine/style"
	"cups-template/engine/units"
)

type Options struct {
	DPI           float64
	Fonts         *font.Manager
	Images        *imagecodec.Registry
	AssetBasePath string

	pageWidth float64
}

type Box struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

type EdgesPx struct {
	Top, Right, Bottom, Left float64
}

type Node struct {
	DOM      *dom.Node
	Box      Box
	Padding  EdgesPx
	Margin   EdgesPx
	Children []*Node

	Text    string
	Image   image.Image
	Leaders []Leader

	// gap is the space between the children of a Row, already limited to the row width.
	gap float64
}

// Leader is a fill sequence (e.g. dots) drawn between row children.
type Leader struct {
	X, Y, Width, Height float64
	Text                string
	FontFamily          string
	FontSize            float64
	FontWeight          int
}

type Tree struct {
	Root *Node
	DPI  float64
}

// PaperSideInsetPx reserves space on each side of the page so content stays
// visible when the paper roll is slightly off-center in the printer.
const PaperSideInsetPx = 20

// defaultQRSize is the side in dots of a QRCode without width or height: enough for a Pix code.
const defaultQRSize = 240

const (
	// maxImageHeightPx limits an image on its own: 1 m of paper at 203 DPI.
	maxImageHeightPx = 8000
	// maxPagePixels limits the whole receipt (200 MB of bitmap, about 10 m of 80mm paper).
	maxPagePixels = 50_000_000
	// roundingPx absorbs floating point noise when comparing widths.
	roundingPx = 0.01
)

func Compute(doc *dom.Document, opts Options) (*Tree, error) {
	if doc == nil || doc.Root == nil {
		return nil, fmt.Errorf("document is empty")
	}
	if opts.DPI <= 0 {
		opts.DPI = 96
	}
	if opts.Fonts == nil {
		return nil, fmt.Errorf("font manager is required")
	}
	if opts.Images == nil {
		opts.Images = imagecodec.DefaultRegistry()
	}

	b := builder{doc: doc, opts: opts, images: map[string]image.Image{}}
	root := b.build(doc.Root)

	pageWidth := resolveLength(root.DOM.Style.Width, opts.DPI, 0)
	if pageWidth <= 0 {
		pageWidth = units.Mm(80).ToPixels(opts.DPI, 0)
	}

	opts.pageWidth = pageWidth

	if err := measure(root, pageWidth, pageWidth, true, opts); err != nil {
		return nil, err
	}
	position(root, 0, 0, opts)

	if w, h := extent(root); w*h > maxPagePixels {
		return nil, fmt.Errorf("receipt is too large: %.0fx%.0f px (check height, padding and margin values)", w, h)
	}

	return &Tree{Root: root, DPI: opts.DPI}, nil
}

// extent returns the right and bottom edges of everything the tree draws.
func extent(n *Node) (right, bottom float64) {
	right, bottom = n.Box.X+n.Box.Width, n.Box.Y+n.Box.Height
	for _, child := range n.Children {
		r, b := extent(child)
		right, bottom = math.Max(right, r), math.Max(bottom, b)
	}
	return right, bottom
}

type builder struct {
	doc  *dom.Document
	opts Options
	// images keeps what was already loaded, including failures (nil), so a logo used twice is
	// fetched, and waited for, only once.
	images map[string]image.Image
}

func (b *builder) build(n *dom.Node) *Node {
	out := &Node{
		DOM:  n,
		Text: strings.TrimSpace(n.Text),
	}
	for _, child := range n.Children {
		if child.Type != dom.TypeImage {
			out.Children = append(out.Children, b.build(child))
			continue
		}
		// An image that cannot be loaded leaves the layout: the receipt prints without it
		// and without a hole in its place.
		if img := b.load(child.Style.Src); img != nil {
			node := b.build(child)
			node.Image = img
			out.Children = append(out.Children, node)
		}
	}
	return out
}

func (b *builder) load(src string) image.Image {
	if src == "" {
		b.doc.Warn("image without src ignored")
		return nil
	}
	if img, ok := b.images[src]; ok {
		return img
	}
	img, err := b.opts.Images.DecodeSource(src, b.opts.AssetBasePath)
	if err == nil && (img == nil || img.Bounds().Empty()) {
		err = errors.New("image is empty")
	}
	if err != nil {
		// url.Error repeats the address, which may be long or carry a token.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		b.doc.Warn("image %q not printed: %v", shortSource(src), err)
		img = nil
	}
	b.images[src] = img
	return img
}

// shortSource identifies an image in a warning without a whole data URI or a URL query.
func shortSource(src string) string {
	if strings.HasPrefix(src, "data:") {
		src, _, _ = strings.Cut(src, ",")
	} else if strings.Contains(src, "://") {
		src, _, _ = strings.Cut(src, "?")
	}
	if r := []rune(src); len(r) > 100 {
		src = string(r[:100]) + "..."
	}
	return src
}

// measure sizes n to fit availableWidth. Percentages refer to percentBase, which differs from
// availableWidth only in a Row, where a child may get less than the line.
func measure(n *Node, availableWidth, percentBase float64, stretch bool, opts Options) error {
	st := n.DOM.Style
	n.Margin = fitEdges(resolveEdges(st.Margin, opts.DPI, percentBase), availableWidth, opts.pageWidth)
	innerAvail := math.Max(0, availableWidth-n.Margin.Left-n.Margin.Right)
	innerBase := math.Max(0, percentBase-n.Margin.Left-n.Margin.Right)
	n.Padding = resolveEdges(st.Padding, opts.DPI, innerBase)
	if n.DOM.Type == dom.TypePage {
		n.Padding.Left += PaperSideInsetPx
		n.Padding.Right += PaperSideInsetPx
	}
	n.Padding = fitEdges(n.Padding, innerAvail, opts.pageWidth)

	contentAvail := math.Max(0, innerAvail-n.Padding.Left-n.Padding.Right)

	// Nothing may be wider than its place: the renderer would shrink the whole receipt.
	explicitW := math.Min(resolveLength(st.Width, opts.DPI, innerBase), contentAvail)
	explicitH := resolveLength(st.Height, opts.DPI, 0)

	switch n.DOM.Type {
	case dom.TypePage:
		n.Box.Width = innerAvail
		if err := measureChildrenColumn(n, contentAvail, opts); err != nil {
			return err
		}
		contentH := childrenColumnHeight(n, opts)
		if explicitH > 0 {
			n.Box.Height = explicitH
		} else {
			n.Box.Height = n.Padding.Top + n.Padding.Bottom + contentH
		}

	case dom.TypeColumn:
		width := contentAvail
		if explicitW > 0 {
			width = explicitW
		}
		n.Box.Width = width + n.Padding.Left + n.Padding.Right
		if err := measureChildrenColumn(n, width, opts); err != nil {
			return err
		}
		contentH := childrenColumnHeight(n, opts)
		if explicitH > 0 {
			n.Box.Height = explicitH
		} else {
			n.Box.Height = n.Padding.Top + n.Padding.Bottom + contentH
		}

	case dom.TypeRow:
		width := contentAvail
		if explicitW > 0 {
			width = explicitW
		}
		n.Box.Width = width + n.Padding.Left + n.Padding.Right
		if err := measureChildrenRow(n, width, opts); err != nil {
			return err
		}
		contentH := childrenRowHeight(n)
		if explicitH > 0 {
			n.Box.Height = explicitH
		} else {
			n.Box.Height = n.Padding.Top + n.Padding.Bottom + contentH
		}

	case dom.TypeText:
		fontSize := resolveLength(st.FontSize, opts.DPI, 0)
		if fontSize <= 0 {
			fontSize = 14
		}
		maxContentW := contentAvail
		if explicitW > 0 {
			maxContentW = explicitW
		} else if stretch && contentAvail > 0 {
			maxContentW = contentAvail
		}

		lines, lineH, err := wrapText(opts.Fonts, st.Font, int(st.FontWeight), fontSize, n.DOM.Text, maxContentW)
		if err != nil {
			return err
		}
		n.Text = strings.Join(lines, "\n")

		tw := 0.0
		for _, line := range lines {
			lw, _, err := opts.Fonts.Measure(st.Font, int(st.FontWeight), fontSize, line)
			if err != nil {
				return err
			}
			if lw > tw {
				tw = lw
			}
		}
		th := lineH * float64(len(lines))

		switch {
		case explicitW > 0:
			n.Box.Width = explicitW + n.Padding.Left + n.Padding.Right
		case stretch && contentAvail > 0:
			n.Box.Width = contentAvail + n.Padding.Left + n.Padding.Right
		case contentAvail > 0 && tw > contentAvail:
			n.Box.Width = contentAvail + n.Padding.Left + n.Padding.Right
		default:
			n.Box.Width = tw + n.Padding.Left + n.Padding.Right
		}
		if explicitH > 0 {
			n.Box.Height = explicitH
		} else {
			n.Box.Height = th + n.Padding.Top + n.Padding.Bottom
		}

	case dom.TypeImage:
		iw, ih := 0.0, 0.0
		if n.Image != nil {
			b := n.Image.Bounds()
			iw = float64(b.Dx())
			ih = float64(b.Dy())
		}
		// The requested width, not the limited one: both sides are reduced together below.
		w := resolveLength(st.Width, opts.DPI, innerBase)
		h := explicitH
		if w <= 0 && h <= 0 {
			w = iw
			h = ih
		} else if w > 0 && h <= 0 && iw > 0 {
			h = w * ih / iw
		} else if h > 0 && w <= 0 && ih > 0 {
			w = h * iw / ih
		}
		if w <= 0 {
			w = 64
		}
		if h <= 0 {
			h = 64
		}
		if scale := math.Min(contentAvail/w, maxImageHeightPx/h); scale < 1 {
			w *= scale
			h *= scale
		}
		n.Box.Width = w + n.Padding.Left + n.Padding.Right
		n.Box.Height = h + n.Padding.Top + n.Padding.Bottom

	case dom.TypeDivider:
		n.Box.Width = contentAvail + n.Padding.Left + n.Padding.Right
		if st.Char != "" {
			fontSize := resolveLength(st.FontSize, opts.DPI, 0)
			if fontSize <= 0 {
				fontSize = 14
			}
			_, th, err := opts.Fonts.Measure(st.Font, int(st.FontWeight), fontSize, st.Char)
			if err != nil {
				return err
			}
			n.Text = repeatChar(st.Char, contentAvail, st.Font, int(st.FontWeight), fontSize, opts.Fonts)
			if explicitH > 0 {
				n.Box.Height = explicitH
			} else {
				n.Box.Height = th + n.Padding.Top + n.Padding.Bottom
			}
			break
		}
		stroke := resolveLength(st.Border.Width, opts.DPI, 0)
		if stroke <= 0 {
			stroke = 1
		}
		if explicitH > 0 {
			n.Box.Height = explicitH
		} else {
			n.Box.Height = stroke + n.Padding.Top + n.Padding.Bottom
		}

	case dom.TypeSpacer:
		h := explicitH
		if h <= 0 {
			h = 8
		}
		w := contentAvail
		if explicitW > 0 {
			w = explicitW
		}
		n.Box.Width = w + n.Padding.Left + n.Padding.Right
		n.Box.Height = h + n.Padding.Top + n.Padding.Bottom

	case dom.TypeQRCode:
		size := explicitW
		if size <= 0 {
			size = explicitH
		}
		if size <= 0 {
			size = defaultQRSize
		}
		size = math.Min(size, contentAvail)
		n.Box.Width = size + n.Padding.Left + n.Padding.Right
		n.Box.Height = size + n.Padding.Top + n.Padding.Bottom

	case dom.TypeBarcode:
		w := explicitW
		h := explicitH
		if w <= 0 {
			w = contentAvail
		}
		if h <= 0 {
			h = 48
		}
		n.Box.Width = w + n.Padding.Left + n.Padding.Right
		n.Box.Height = h + n.Padding.Top + n.Padding.Bottom

	default:
		return fmt.Errorf("unsupported node type %s", n.DOM.Type)
	}

	n.Box.Width += n.Margin.Left + n.Margin.Right
	n.Box.Height += n.Margin.Top + n.Margin.Bottom
	return nil
}

func measureChildrenColumn(n *Node, contentAvail float64, opts Options) error {
	for _, child := range n.Children {
		if err := measure(child, contentAvail, contentAvail, true, opts); err != nil {
			return err
		}
	}
	return nil
}

// measureChildrenRow gives each child its width: fixed and percentage widths are honored first
// and automatic children share the rest. Only what does not fit is taken back.
func measureChildrenRow(n *Node, contentAvail float64, opts Options) error {
	count := len(n.Children)
	if count == 0 {
		return nil
	}

	var fixed, percent, auto []*rowItem
	needed := 0.0
	for _, child := range n.Children {
		item := &rowItem{node: child}
		var err error
		if item.min, item.max, err = contentWidths(child, contentAvail, opts); err != nil {
			return err
		}
		needed += math.Min(item.min, contentAvail/float64(count))

		width := child.DOM.Style.Width
		if width.IsAuto() {
			auto = append(auto, item)
			continue
		}
		if err := measure(child, contentAvail, contentAvail, false, opts); err != nil {
			return err
		}
		item.width = child.Box.Width
		if width.IsPercent() {
			percent = append(percent, item)
		} else {
			fixed = append(fixed, item)
		}
	}

	n.gap = resolveLength(n.DOM.Style.Gap, opts.DPI, contentAvail)
	if count > 1 {
		n.gap = math.Min(n.gap, math.Max(0, contentAvail-needed)/float64(count-1))
	}
	space := contentAvail - n.gap*float64(count-1)

	// Automatic children keep at least their longest word, up to an equal share of the row.
	reserved := 0.0
	for _, item := range auto {
		reserved += item.min
	}
	reserved = math.Min(reserved, space*float64(len(auto))/float64(count))

	sized := append(append([]*rowItem{}, percent...), fixed...)
	taken := 0.0
	for _, item := range sized {
		taken += item.width
	}
	if excess := taken - (space - reserved); excess > roundingPx {
		// Blank space goes first, then lines wrap; words break only as a last resort.
		toMax := func(i *rowItem) float64 { return i.max }
		toMin := func(i *rowItem) float64 { return i.min }
		left := shrink(percent, toMax, excess)
		left = shrink(percent, toMin, left)
		left = shrink(fixed, toMax, left)
		left = shrink(fixed, toMin, left)
		shrink(sized, func(*rowItem) float64 { return 0 }, left)
		for _, item := range sized {
			if err := measure(item.node, item.width, contentAvail, false, opts); err != nil {
				return err
			}
		}
		taken = space - reserved
	}

	remaining := math.Max(0, space-taken)
	autoTotal := 0.0
	autoNodes := make([]*Node, 0, len(auto))
	for _, item := range auto {
		if err := measure(item.node, remaining, contentAvail, false, opts); err != nil {
			return err
		}
		autoTotal += item.node.Box.Width
		autoNodes = append(autoNodes, item.node)
	}
	if autoTotal > remaining+roundingPx {
		wide, share := splitRow(autoNodes, remaining)
		for _, child := range wide {
			if err := measure(child, share, contentAvail, true, opts); err != nil {
				return err
			}
		}
	}
	return nil
}

type rowItem struct {
	node     *Node
	width    float64
	min, max float64
}

// shrink takes excess from the items, in proportion to what each has above its floor, and
// returns what could not be taken.
func shrink(items []*rowItem, floor func(*rowItem) float64, excess float64) float64 {
	spare := 0.0
	for _, item := range items {
		spare += math.Max(0, item.width-floor(item))
	}
	if excess <= 0 || spare <= 0 {
		return excess
	}
	take := math.Min(excess, spare)
	for _, item := range items {
		item.width -= math.Max(0, item.width-floor(item)) * take / spare
	}
	return excess - take
}

// contentWidths returns the narrowest width that does not break a word (or make a code
// unreadable) and the width in which the content fits without wrapping, both with edges.
func contentWidths(n *Node, base float64, opts Options) (minW, maxW float64, err error) {
	st := n.DOM.Style
	explicit := 0.0
	if !st.Width.IsPercent() {
		explicit = resolveLength(st.Width, opts.DPI, 0)
	}

	switch n.DOM.Type {
	case dom.TypeText:
		size := resolveLength(st.FontSize, opts.DPI, 0)
		if size <= 0 {
			size = 14
		}
		for _, line := range splitLines(n.DOM.Text) {
			w, _, err := opts.Fonts.Measure(st.Font, int(st.FontWeight), size, line)
			if err != nil {
				return 0, 0, err
			}
			maxW = math.Max(maxW, w)
			for _, word := range strings.Fields(line) {
				w, _, err := opts.Fonts.Measure(st.Font, int(st.FontWeight), size, word)
				if err != nil {
					return 0, 0, err
				}
				minW = math.Max(minW, w)
			}
		}
	case dom.TypeRow, dom.TypeColumn, dom.TypePage:
		for _, child := range n.Children {
			lo, hi, err := contentWidths(child, base, opts)
			if err != nil {
				return 0, 0, err
			}
			if n.DOM.Type == dom.TypeRow {
				minW += lo
				maxW += hi
			} else {
				minW = math.Max(minW, lo)
				maxW = math.Max(maxW, hi)
			}
		}
		if n.DOM.Type == dom.TypeRow && len(n.Children) > 1 {
			gaps := math.Max(0, resolveLength(st.Gap, opts.DPI, base)) * float64(len(n.Children)-1)
			minW += gaps
			maxW += gaps
		}
	case dom.TypeImage:
		maxW = explicit
		if maxW <= 0 {
			b := n.Image.Bounds()
			maxW = float64(b.Dx())
			if h := resolveLength(st.Height, opts.DPI, 0); h > 0 {
				maxW = h * float64(b.Dx()) / float64(b.Dy())
			}
		}
		minW = maxW / 4
	case dom.TypeQRCode:
		maxW = explicit
		if maxW <= 0 {
			maxW = resolveLength(st.Height, opts.DPI, 0)
		}
		if maxW <= 0 {
			maxW = defaultQRSize
		}
		minW = maxW
	case dom.TypeBarcode:
		maxW = explicit
		if maxW <= 0 {
			maxW = 160
		}
		minW = maxW
	}

	margin := resolveEdges(st.Margin, opts.DPI, base)
	padding := resolveEdges(st.Padding, opts.DPI, base)
	edges := margin.Left + margin.Right + padding.Left + padding.Right
	return math.Max(0, minW+edges), math.Max(0, maxW+edges), nil
}

// splitRow shares the width of a row whose children do not fit. Children narrower than their
// share (a quantity, a price) keep their own width; the wide ones split what is left and wrap.
func splitRow(children []*Node, width float64) (wide []*Node, share float64) {
	wide = children
	for {
		share = width / float64(len(wide))
		var wider []*Node
		for _, child := range wide {
			if child.Box.Width > share {
				wider = append(wider, child)
			} else {
				width -= child.Box.Width
			}
		}
		if len(wider) == 0 || len(wider) == len(wide) {
			return wide, share
		}
		wide = wider
	}
}

func childrenColumnHeight(n *Node, opts Options) float64 {
	if len(n.Children) == 0 {
		return 0
	}
	gap := resolveLength(n.DOM.Style.Gap, opts.DPI, 0)
	total := 0.0
	for i, child := range n.Children {
		total += child.Box.Height
		if i < len(n.Children)-1 {
			total += gap
		}
	}
	return total
}

func childrenRowHeight(n *Node) float64 {
	maxH := 0.0
	for _, child := range n.Children {
		if child.Box.Height > maxH {
			maxH = child.Box.Height
		}
	}
	return maxH
}

func position(n *Node, x, y float64, opts Options) {
	n.Box.X = x
	n.Box.Y = y

	contentX := x + n.Margin.Left + n.Padding.Left
	contentY := y + n.Margin.Top + n.Padding.Top
	contentW := n.Box.Width - n.Margin.Left - n.Margin.Right - n.Padding.Left - n.Padding.Right
	contentH := n.Box.Height - n.Margin.Top - n.Margin.Bottom - n.Padding.Top - n.Padding.Bottom

	switch n.DOM.Type {
	case dom.TypePage, dom.TypeColumn:
		positionColumnChildren(n, contentX, contentY, contentW, opts)
	case dom.TypeRow:
		positionRowChildren(n, contentX, contentY, contentW, contentH, opts)
	}
}

func positionColumnChildren(n *Node, x, y, contentW float64, opts Options) {
	gap := resolveLength(n.DOM.Style.Gap, opts.DPI, contentW)
	cy := y
	for i, child := range n.Children {
		cx := x
		childContentW := child.Box.Width - child.Margin.Left - child.Margin.Right
		switch n.DOM.Style.Align {
		case style.AlignCenter:
			cx = x + (contentW-childContentW)/2 - child.Margin.Left
		case style.AlignEnd:
			cx = x + contentW - childContentW - child.Margin.Left
		}
		position(child, cx, cy, opts)
		cy += child.Box.Height
		if i < len(n.Children)-1 {
			cy += gap
		}
	}
}

func positionRowChildren(n *Node, x, y, contentW, contentH float64, opts Options) {
	gap := n.gap
	count := len(n.Children)
	if count == 0 {
		return
	}

	totalW := 0.0
	for _, child := range n.Children {
		totalW += child.Box.Width
	}
	if count > 1 {
		totalW += gap * float64(count-1)
	}

	startX := x
	spacing := gap

	switch n.DOM.Style.Justify {
	case style.JustifyCenter:
		startX = x + (contentW-totalW)/2
	case style.JustifyEnd:
		startX = x + contentW - totalW
	case style.JustifyBetween:
		if count > 1 {
			childrenW := 0.0
			for _, child := range n.Children {
				childrenW += child.Box.Width
			}
			spacing = math.Max(gap, (contentW-childrenW)/float64(count-1))
			startX = x
		}
	case style.JustifyAround:
		childrenW := 0.0
		for _, child := range n.Children {
			childrenW += child.Box.Width
		}
		spacing = (contentW - childrenW) / float64(count)
		startX = x + spacing/2
	}

	cx := startX
	for i, child := range n.Children {
		cy := y
		switch n.DOM.Style.Align {
		case style.AlignCenter:
			cy = y + (contentH-child.Box.Height)/2
		case style.AlignEnd:
			cy = y + contentH - child.Box.Height
		}
		position(child, cx, cy, opts)
		cx += child.Box.Width
		if i < count-1 {
			cx += spacing
		}
	}

	if fill := n.DOM.Style.Char; fill != "" && count >= 2 {
		n.Leaders = buildRowLeaders(n, fill, opts)
	}
}

func buildRowLeaders(n *Node, fill string, opts Options) []Leader {
	if opts.Fonts == nil || fill == "" || len(n.Children) < 2 {
		return nil
	}

	fontFamily := n.DOM.Style.Font
	if fontFamily == "" {
		fontFamily = "Arial"
	}
	fontSize := resolveLength(n.DOM.Style.FontSize, opts.DPI, 0)
	fontWeight := int(n.DOM.Style.FontWeight)
	if n.DOM.Style.FillWeight != 0 {
		fontWeight = int(n.DOM.Style.FillWeight)
	}
	if fontSize <= 0 {
		for _, child := range n.Children {
			if child.DOM.Type == dom.TypeText {
				fontSize = resolveLength(child.DOM.Style.FontSize, opts.DPI, 0)
				fontFamily = child.DOM.Style.Font
				if n.DOM.Style.FillWeight == 0 {
					fontWeight = int(child.DOM.Style.FontWeight)
				}
				if fontSize > 0 {
					break
				}
			}
		}
	}
	if fontSize <= 0 {
		fontSize = 12
	}
	if fontFamily == "" {
		fontFamily = "Arial"
	}
	if n.DOM.Style.FillWeight != 0 {
		fontWeight = int(n.DOM.Style.FillWeight)
	}

	_, lineH, err := opts.Fonts.Measure(fontFamily, fontWeight, fontSize, "Mg")
	if err != nil || lineH <= 0 {
		lineH = fontSize
	}

	var leaders []Leader
	for i := 0; i < len(n.Children)-1; i++ {
		left := n.Children[i]
		right := n.Children[i+1]
		gapStart := left.Box.X + left.Box.Width
		gapEnd := right.Box.X
		gapW := gapEnd - gapStart
		if gapW <= 1 {
			continue
		}

		spaceW, _, err := opts.Fonts.Measure(fontFamily, fontWeight, fontSize, " ")
		if err != nil || spaceW <= 0 {
			spaceW = fontSize * 0.3
		}
		innerStart := gapStart + spaceW
		innerW := gapW - 2*spaceW
		if innerW <= spaceW {
			continue
		}

		text := repeatChar(fill, innerW, fontFamily, fontWeight, fontSize, opts.Fonts)
		if text == "" {
			continue
		}
		leftContent := left.ContentBox()
		leaders = append(leaders, Leader{
			X:          innerStart,
			Y:          leftContent.Y,
			Width:      innerW,
			Height:     lineH,
			Text:       text,
			FontFamily: fontFamily,
			FontSize:   fontSize,
			FontWeight: fontWeight,
		})
	}
	return leaders
}

func resolveLength(l units.Length, dpi, parent float64) float64 {
	if l.IsAuto() {
		return 0
	}
	return l.ToPixels(dpi, parent)
}

func resolveEdges(e style.Edges, dpi, parent float64) EdgesPx {
	return EdgesPx{
		Top:    resolveLength(e.Top, dpi, parent),
		Right:  resolveLength(e.Right, dpi, parent),
		Bottom: resolveLength(e.Bottom, dpi, parent),
		Left:   resolveLength(e.Left, dpi, parent),
	}
}

// fitEdges keeps the left and right edges from using the whole width, which would leave no room
// for the content, and from making it wider than the page when they are negative.
func fitEdges(e EdgesPx, available, pageWidth float64) EdgesPx {
	sum := e.Left + e.Right
	scale := 1.0
	switch {
	case sum > 0 && sum >= available:
		scale = available / 2 / sum
	case available-sum > pageWidth && sum < 0:
		scale = (pageWidth - available) / -sum
	}
	e.Left *= scale
	e.Right *= scale
	return e
}

func (n *Node) ContentBox() Box {
	return Box{
		X:      n.Box.X + n.Margin.Left + n.Padding.Left,
		Y:      n.Box.Y + n.Margin.Top + n.Padding.Top,
		Width:  n.Box.Width - n.Margin.Left - n.Margin.Right - n.Padding.Left - n.Padding.Right,
		Height: n.Box.Height - n.Margin.Top - n.Margin.Bottom - n.Padding.Top - n.Padding.Bottom,
	}
}

func (n *Node) BorderBox() Box {
	return Box{
		X:      n.Box.X + n.Margin.Left,
		Y:      n.Box.Y + n.Margin.Top,
		Width:  n.Box.Width - n.Margin.Left - n.Margin.Right,
		Height: n.Box.Height - n.Margin.Top - n.Margin.Bottom,
	}
}

func repeatChar(char string, maxWidth float64, family string, weight int, size float64, fonts *font.Manager) string {
	if char == "" || maxWidth <= 0 {
		return ""
	}
	cw, _, err := fonts.Measure(family, weight, size, char)
	if err != nil || cw <= 0 {
		return char
	}
	count := int(maxWidth / cw)
	if count < 1 {
		count = 1
	}
	return strings.Repeat(char, count)
}

func wrapText(fonts *font.Manager, family string, weight int, size float64, text string, maxWidth float64) ([]string, float64, error) {
	_, lineH, err := fonts.Measure(family, weight, size, "Mg")
	if err != nil {
		return nil, 0, err
	}
	if lineH <= 0 {
		lineH = size
	}
	maxWidth += roundingPx

	var lines []string
	for _, line := range splitLines(text) {
		wrapped, err := wrapLine(fonts, family, weight, size, line, maxWidth)
		if err != nil {
			return nil, 0, err
		}
		lines = append(lines, wrapped...)
	}
	return lines, lineH, nil
}

// splitLines returns the lines the content asks for. The blank space around the text and the
// indentation of each line come from how the XML was written, so they are removed.
func splitLines(text string) []string {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
}

func wrapLine(fonts *font.Manager, family string, weight int, size float64, text string, maxWidth float64) ([]string, error) {
	tw, _, err := fonts.Measure(family, weight, size, text)
	if err != nil {
		return nil, err
	}
	if tw <= maxWidth {
		return []string{text}, nil
	}

	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}, nil
	}

	var lines []string
	current := words[0]
	for _, word := range words[1:] {
		candidate := current + " " + word
		cw, _, err := fonts.Measure(family, weight, size, candidate)
		if err != nil {
			return nil, err
		}
		if cw <= maxWidth {
			current = candidate
			continue
		}
		lines = append(lines, breakLongWord(fonts, family, weight, size, current, maxWidth)...)
		current = word
	}
	lines = append(lines, breakLongWord(fonts, family, weight, size, current, maxWidth)...)
	return lines, nil
}

func breakLongWord(fonts *font.Manager, family string, weight int, size float64, word string, maxWidth float64) []string {
	tw, _, err := fonts.Measure(family, weight, size, word)
	if err != nil || tw <= maxWidth || maxWidth <= 0 {
		return []string{word}
	}

	var lines []string
	runes := []rune(word)
	start := 0
	for start < len(runes) {
		end := start + 1
		for end <= len(runes) {
			part := string(runes[start:end])
			pw, _, err := fonts.Measure(family, weight, size, part)
			if err != nil || pw > maxWidth {
				break
			}
			end++
		}
		if end == start+1 {
			lines = append(lines, string(runes[start:end]))
			start = end
			continue
		}
		lines = append(lines, string(runes[start:end-1]))
		start = end - 1
	}
	return lines
}
