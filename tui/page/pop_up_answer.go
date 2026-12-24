package page

// PopUpAnswerVo is what a key did to an open pop-up.
type PopUpAnswerVo int

// The answers.
const (
	// PopUpPending keeps the pop-up open.
	PopUpPending PopUpAnswerVo = iota
	// PopUpAccepted closes it: the Developer chose.
	PopUpAccepted
	// PopUpDismissed closes it: the Developer chose nothing.
	PopUpDismissed
)
