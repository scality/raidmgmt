package controllergetter

import (
	"strings"

	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
)

// ParsePersonality maps the personality label of any supported CLI to a
// Personality. An empty label stays empty: the controller does not report it.
//
// The same mode has several spellings: "RAID-Mode " (storcli), "RAID"
// (storcli2) and "RAID Mode" (ssacli), or "eHBA", "eHBA Personality" and
// "eHBA-PerfIT" (storcli2). Only the first word names the mode.
func ParsePersonality(label string) raidcontroller.Personality {
	words := strings.FieldsFunc(label, func(r rune) bool { return r == ' ' || r == '-' })
	if len(words) == 0 {
		return ""
	}

	switch strings.ToLower(words[0]) {
	case "raid":
		return raidcontroller.PersonalityRAID
	case "hba":
		return raidcontroller.PersonalityHBA
	case "ehba":
		return raidcontroller.PersonalityEHBA
	case "jbod":
		return raidcontroller.PersonalityJBOD
	case "mixed":
		return raidcontroller.PersonalityMixed
	default:
		return raidcontroller.PersonalityUnknown
	}
}

// ParsePresence maps the "Present"/"Absent" value that storcli and storcli2
// print for a hardware part. Any other value gives nil: not reported.
func ParsePresence(value string) *bool {
	var present bool

	switch strings.ToLower(strings.TrimSpace(value)) {
	case "present":
		present = true
	case "absent":
	default:
		return nil
	}

	return &present
}
