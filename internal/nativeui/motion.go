package nativeui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The four lengths a small piece of the interface may take to change. Callers
// name the one that fits and never write a duration of their own.
const (
	// motionColor eases a face between rest, hover and selection.
	motionColor = 120 * time.Millisecond
	// motionRow is a row or small item arriving, leaving or turning (a chevron).
	motionRow = 140 * time.Millisecond
	// motionPanel is a chip, card or panel growing, shrinking or sliding.
	motionPanel = 160 * time.Millisecond
	// motionHandOver is one shape giving way to the next (the status slot).
	motionHandOver = 180 * time.Millisecond
)

// listRowMotion is for a row of a list that gains and loses rows while it is
// on screen: a new row fades in, a removed one collapses to nothing, and the
// rows around them slide into the gap instead of jumping.
var listRowMotion = ui.ElementTransition{
	Colors: true, Position: true, Duration: motionRow,
	Enter: &ui.Motion{},
	Exit:  &ui.Motion{Collapse: true},
}

// paneEnterFrom is a pane that replaces another in the same parent: it slides
// dx DIPs while it fades in, in motionPanel.
func paneEnterFrom(dx float32) ui.ElementTransition {
	return ui.ElementTransition{Duration: motionPanel, Enter: &ui.Motion{X: dx}}
}

// pressScale is how far a pressed control sinks. 3% reads as a physical press
// on a 28-36pt button and is invisible on a large card.
const pressScale float32 = 0.97

// motionPress is the sink and the rebound: a short curve (a spring would
// overshoot on a 100ms touch and look like a wobble).
const motionPressLength = 100 * time.Millisecond

var motionPress = ui.Animation{Duration: motionPressLength, Ease: ui.EaseOut}

// pressFeedback sinks el while the pointer holds it down. AnimatePose runs on
// the transform/opacity channel (no relayout) and settles at once under Reduce
// Motion.
func pressFeedback(el ui.Element) ui.Element {
	pose := ui.Pose{}
	if el.Pressed() {
		pose.Scale = pressScale
	}
	return el.AnimatePose(pose, motionPress)
}
