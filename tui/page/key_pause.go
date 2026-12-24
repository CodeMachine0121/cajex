package page

import "time"

// KeyPauseLength is how long no key may come before keys count again.
const KeyPauseLength = time.Second

// KeyPauseDomain tells keys that were on their way to something that is gone from keys meant for what is there now: while
// it runs, a key is not meant for what is on screen. Whoever holds such a key back begins the pause again.
type KeyPauseDomain struct {
	clock  func() time.Time
	endsAt time.Time
}

// NewKeyPauseDomain starts with no pause running.
func NewKeyPauseDomain(clock func() time.Time) *KeyPauseDomain { return &KeyPauseDomain{clock: clock} }

// Begin starts the pause, or starts it again.
func (p *KeyPauseDomain) Begin() { p.endsAt = p.clock().Add(KeyPauseLength) }

// End lets keys count at once.
func (p *KeyPauseDomain) End() { p.endsAt = time.Time{} }

// IsRunning reports whether keys do not count yet.
func (p *KeyPauseDomain) IsRunning() bool { return p.clock().Before(p.endsAt) }
