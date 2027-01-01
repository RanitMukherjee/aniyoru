//go:build unix

package graphics

import (
	"os"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// Detect asks the terminal whether it can draw Sixel images. It must run before
// anything else reads the terminal.
func Detect() Terminal {
	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(in) || !term.IsTerminal(out) {
		return Terminal{}
	}
	state, err := term.MakeRaw(in)
	if err != nil {
		return Terminal{}
	}
	defer func() { _ = term.Restore(in, state) }()

	// Cell size first, then device attributes: every terminal answers the
	// latter, so its reply marks the end.
	if _, err := os.Stdout.WriteString("\x1b[16t\x1b[c"); err != nil {
		return Terminal{}
	}
	var reply []byte
	buf := make([]byte, 128)
	deadline := time.Now().Add(500 * time.Millisecond)
	for !attributesRE.Match(reply) {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		fds := []unix.PollFd{{Fd: int32(in), Events: unix.POLLIN}}
		if n, err := unix.Poll(fds, int(left.Milliseconds())+1); err == unix.EINTR {
			continue
		} else if err != nil || n == 0 {
			break
		}
		n, err := unix.Read(in, buf)
		if err != nil || n == 0 {
			break
		}
		reply = append(reply, buf[:n]...)
	}

	fallbackW, fallbackH := 0, 0
	if ws, err := unix.IoctlGetWinsize(out, unix.TIOCGWINSZ); err == nil && ws.Col > 0 && ws.Row > 0 {
		fallbackW, fallbackH = int(ws.Xpixel/ws.Col), int(ws.Ypixel/ws.Row)
	}
	return parseReplies(strings.ToValidUTF8(string(reply), ""), fallbackW, fallbackH)
}
