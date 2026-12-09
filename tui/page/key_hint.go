package page

// KeyHintVo is one "key label" pair of the bottom line or the key list.
type KeyHintVo struct {
	Key   string
	Label string
}

// HintSelectText and HintSelectOverMouseProgram tell how the mouse selects and copies text.
var (
	HintSelectText             = KeyHintVo{Key: "drag", Label: "select & copy"}
	HintSelectOverMouseProgram = KeyHintVo{Key: "shift+drag", Label: "select over a mouse app"}
)

// HintPolicyVo is how a page wants the global hints (ctrl+p projects · …) after its own on the bottom line.
type HintPolicyVo int

// The policies: the default cuts a long line with an ellipsis.
const (
	HintsTruncate HintPolicyVo = iota
	// HintsAppendIfFit adds the global hints only when the whole line fits; otherwise it ends after the page's own.
	HintsAppendIfFit
	// HintsOnly shows the page's own hints alone.
	HintsOnly
)

// DefaultWidth and DefaultHeight are a page's size before the window learned its own: an 80×24 terminal without the
// top bar and the bottom line.
const (
	DefaultWidth  = 80
	DefaultHeight = 22
)
