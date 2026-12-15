package setup

import "time"

// hakoStatus is what hako says of itself on its web port.
type hakoStatus struct {
	Version       string `json:"version"`
	SetupRequired *bool  `json:"setupRequired"`
	// Starting: the port is open, the site not yet (app.starting).
	Starting bool `json:"starting"`
}

// waitAnswer asks status every poll until it answers as version with the
// site up (true), stopped says the service stopped, or it waits in vain:
// quiet more than silent, or starting more than slow in all (false).
func waitAnswer(status func() (hakoStatus, bool), stopped func() bool, version string, silent, slow, poll time.Duration) bool {
	start := time.Now()
	deadline := start.Add(silent)
	for !stopped() {
		st, ok := status()
		if ok && st.Version == version {
			if !st.Starting {
				return true
			}
			deadline = time.Now().Add(silent)
			if end := start.Add(slow); deadline.After(end) {
				deadline = end
			}
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(poll)
	}
	return false
}
