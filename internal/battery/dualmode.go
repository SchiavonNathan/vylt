package battery

import (
	"sort"
	"strings"
	"unicode"

	"vylt/internal/config"
)

// NormalizeDualModeName strips common transport/receiver suffixes so dual-mode peripherals
// (e.g. "ATK F1 Ultimate 2.4G" vs "ATK F1 Ultimate BT") can be recognized as the same device.
func NormalizeDualModeName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	// Replace punctuation separators with spaces
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	tokens := strings.Fields(b.String())
	if len(tokens) == 0 {
		return ""
	}
	stop := map[string]bool{
		"2.4g": true, "2.4ghz": true, "2.4": true, "ghz": true,
		"bt": true, "ble": true, "bluetooth": true,
		"usb": true, "wired": true, "cable": true,
		"wireless": true, "receiver": true, "dongle": true,
		"5.0": true, "5.1": true, "5.2": true, "5.3": true, "3.0": true,
		"1k": true, "2k": true, "4k": true, "8k": true,
	}
	var kept []string
	for _, tok := range tokens {
		if stop[tok] {
			continue
		}
		kept = append(kept, tok)
	}
	if len(kept) == 0 {
		return strings.Join(tokens, " ")
	}
	return strings.Join(kept, " ")
}

// MergeDualModeDevices combines raw devices that resolve to the same canonical ID via cfg.DeviceLinks.
// It keeps the best live telemetry while preserving a single continuous canonical ID and history.
func MergeDualModeDevices(raw []DeviceBattery, cfg *config.Store) []DeviceBattery {
	if len(raw) == 0 {
		return nil
	}
	type group struct {
		canonicalID string
		members     []DeviceBattery
		order       int
	}
	groups := make(map[string]*group, len(raw))
	var orderList []*group

	for _, d := range raw {
		cid := d.ID
		if cfg != nil {
			cid = cfg.ResolveCanonicalID(d.ID)
		}
		g, ok := groups[cid]
		if !ok {
			g = &group{canonicalID: cid, order: len(orderList)}
			groups[cid] = g
			orderList = append(orderList, g)
		}
		g.members = append(g.members, d)
	}

	out := make([]DeviceBattery, 0, len(orderList))
	for _, g := range orderList {
		merged := mergeDeviceGroup(g.canonicalID, g.members)
		if cfg != nil {
			aliases := cfg.LinkedAliases(g.canonicalID)
			if len(aliases) > 0 {
				sort.Strings(aliases)
				merged.LinkedIDs = aliases
			}
		}
		out = append(out, merged)
	}
	return out
}

func deviceMergeScore(d DeviceBattery, canonicalID string) int {
	score := 0
	if d.Level >= 0 {
		score += 100
	}
	if d.State == StateCharging || d.State == StateFull {
		score += 30
	} else if d.State == StateDischarging {
		score += 20
	}
	connLow := strings.ToLower(d.Connection)
	if strings.Contains(connLow, "2.4") || strings.Contains(connLow, "usb") {
		score += 10
	}
	if d.VoltageMV > 0 {
		score += 5
	}
	if len(d.SubBatteries) > 0 {
		score += 5
	}
	if d.ID == canonicalID {
		score += 2
	}
	return score
}

func mergeDeviceGroup(canonicalID string, members []DeviceBattery) DeviceBattery {
	if len(members) == 1 {
		d := members[0]
		d.ID = canonicalID
		return d
	}

	bestIdx := 0
	bestScore := deviceMergeScore(members[0], canonicalID)
	for i := 1; i < len(members); i++ {
		if sc := deviceMergeScore(members[i], canonicalID); sc > bestScore {
			bestScore = sc
			bestIdx = i
		}
	}

	res := members[bestIdx]
	res.ID = canonicalID

	// Preserve primary device's name/type/vendor if canonical member was sleeping while alias was active
	for _, m := range members {
		if m.ID == canonicalID {
			if m.Name != "" {
				res.Name = m.Name
			}
			if m.Type != "" && m.Type != TypeOther {
				res.Type = m.Type
			}
			if res.Vendor == "" && m.Vendor != "" {
				res.Vendor = m.Vendor
			}
		}
		if res.VoltageMV == 0 && m.VoltageMV > 0 {
			res.VoltageMV = m.VoltageMV
		}
		if len(res.SubBatteries) == 0 && len(m.SubBatteries) > 0 {
			res.SubBatteries = m.SubBatteries
		}
		if res.LastKnown < 0 && m.LastKnown >= 0 {
			res.LastKnown = m.LastKnown
		}
	}
	return res
}
