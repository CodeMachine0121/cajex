package job

import (
	"fmt"
	"strings"
	"time"
)

const defaultWorktreeGarbageCollectionInterval = 10 * time.Minute

// BackgroundJobSettingsDomain is the resolved configuration of the background jobs.
type BackgroundJobSettingsDomain struct {
	enabled                           bool
	worktreeGarbageCollectionInterval time.Duration
}

// NewBackgroundJobSettingsDomain resolves each setting: chosen at start-up, else from the environment, else the default.
// The switch accepts true/false/on/off/1/0; the interval is a duration, and zero or negative turns the job off.
func NewBackgroundJobSettingsDomain(chosenEnabled, environmentEnabled, chosenInterval, environmentInterval string) (BackgroundJobSettingsDomain, error) {
	enabled := true
	if switchText := firstNonEmpty(chosenEnabled, environmentEnabled); switchText != "" {
		switch strings.ToLower(switchText) {
		case "true", "on", "1":
			enabled = true
		case "false", "off", "0":
			enabled = false
		default:
			return BackgroundJobSettingsDomain{}, fmt.Errorf("invalid background jobs switch %q (use on or off)", switchText)
		}
	}

	interval := defaultWorktreeGarbageCollectionInterval
	if intervalText := firstNonEmpty(chosenInterval, environmentInterval); intervalText != "" {
		parsed, err := time.ParseDuration(intervalText)
		if err != nil {
			return BackgroundJobSettingsDomain{}, fmt.Errorf("invalid worktree gc interval %q (use a duration such as 10m, or 0 to turn it off)", intervalText)
		}
		interval = max(parsed, 0)
	}
	return BackgroundJobSettingsDomain{enabled: enabled, worktreeGarbageCollectionInterval: interval}, nil
}

func firstNonEmpty(first, second string) string {
	if first != "" {
		return first
	}
	return second
}

// Enabled is the master switch: false means no background job starts.
func (s BackgroundJobSettingsDomain) Enabled() bool { return s.enabled }

// WorktreeGarbageCollectionInterval is the time between clean-up passes; zero means off.
func (s BackgroundJobSettingsDomain) WorktreeGarbageCollectionInterval() time.Duration {
	return s.worktreeGarbageCollectionInterval
}
