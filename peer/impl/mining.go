package impl

import "time"

// miningLoop mines pending transactions at the given interval until stop is closed.
func (n *node) miningLoop(stop <-chan struct{}, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()

	for {
		select {
		case <-stop:
			return
		case <-t.C:
			n.MinePendingBlock()
		}
	}
}
