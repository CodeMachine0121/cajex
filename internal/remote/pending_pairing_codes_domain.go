package remote

import "time"

// maxPendingPairingCodes is how many pairing codes may wait to be used at once; a newer one pushes the oldest out.
const maxPendingPairingCodes = 5

// PendingPairingCodesDomain is the pairing codes waiting to be used, oldest first.
type PendingPairingCodesDomain struct {
	codes []PairingCodeDomain
}

// Add takes in a new code, dropping those that have ended and the oldest ones beyond the limit.
func (p *PendingPairingCodesDomain) Add(code PairingCodeDomain, now time.Time) {
	active := make([]PairingCodeDomain, 0, len(p.codes)+1)
	for _, pending := range p.codes {
		if !pending.HasEnded(now) {
			active = append(active, pending)
		}
	}
	active = append(active, code)
	p.codes = active[max(len(active)-maxPendingPairingCodes, 0):]
}

// Redeem uses up the code the candidate matches, or refuses with ErrPairingCodeInvalid; a wrong candidate counts as a
// failed attempt on every code it was compared with.
func (p *PendingPairingCodesDomain) Redeem(candidate string, now time.Time) error {
	refusal := error(ErrPairingCodeInvalid)
	remaining := make([]PairingCodeDomain, 0, len(p.codes))
	for _, pending := range p.codes {
		if refusal != nil && !pending.HasEnded(now) {
			refusal = pending.Redeem(candidate, now)
		}
		if !pending.HasEnded(now) {
			remaining = append(remaining, pending)
		}
	}
	p.codes = remaining
	return refusal
}
