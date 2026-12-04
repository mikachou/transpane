package capture

import (
	"fmt"
	"image"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xinerama"
	"github.com/jezek/xgb/xproto"
)

// platformLayout asks the X server for the monitors (Xinerama, in root
// window coordinates) and whether a compositing manager is running.
//
// kbinani/screenshot measures its rectangles from the first Xinerama screen,
// while GTK (and so the window bounds) uses the root window: Origin is the
// offset between the two, non-zero when the primary monitor is not the
// top-left one.
func platformLayout() (Layout, error) {
	c, err := xgb.NewConn()
	if err != nil {
		return Layout{}, fmt.Errorf("capture: X11: %w", err)
	}
	defer c.Close()

	var l Layout
	if err := xinerama.Init(c); err != nil {
		return Layout{}, fmt.Errorf("capture: Xinerama: %w", err)
	}
	screens, err := xinerama.QueryScreens(c).Reply()
	if err != nil {
		return Layout{}, fmt.Errorf("capture: Xinerama: %w", err)
	}
	for _, s := range screens.ScreenInfo {
		x, y := int(s.XOrg), int(s.YOrg)
		l.Displays = append(l.Displays, image.Rect(x, y, x+int(s.Width), y+int(s.Height)))
	}
	if len(l.Displays) > 0 {
		l.Origin = l.Displays[0].Min
	}
	l.Composited = composited(c)
	return l, nil
}

// composited reports whether a compositing manager owns the
// _NET_WM_CM_S<screen> selection (EWMH). When unsure, it says yes: Grab
// then still checks the captured image.
func composited(c *xgb.Conn) bool {
	name := fmt.Sprintf("_NET_WM_CM_S%d", c.DefaultScreen)
	atom, err := xproto.InternAtom(c, true, uint16(len(name)), name).Reply()
	if err != nil {
		return true
	}
	if atom.Atom == xproto.AtomNone {
		return false // no compositor ever claimed it
	}
	owner, err := xproto.GetSelectionOwner(c, atom.Atom).Reply()
	if err != nil {
		return true
	}
	return owner.Owner != xproto.WindowNone
}
