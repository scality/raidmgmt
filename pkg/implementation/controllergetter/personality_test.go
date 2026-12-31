package controllergetter_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
	"github.com/scality/raidmgmt/pkg/implementation/controllergetter"
)

// TestParsePersonality covers the labels seen in captures, in the vendor guides
// and in outputs published by users.
func TestParsePersonality(t *testing.T) {
	t.Parallel()

	tests := map[string]raidcontroller.Personality{
		"":                 "",
		" ":                "",
		"RAID-Mode ":       raidcontroller.PersonalityRAID,
		"RAID":             raidcontroller.PersonalityRAID,
		"RAID Mode":        raidcontroller.PersonalityRAID,
		"HBA":              raidcontroller.PersonalityHBA,
		"JBOD-Mode":        raidcontroller.PersonalityJBOD,
		"eHBA":             raidcontroller.PersonalityEHBA,
		"eHBA Personality": raidcontroller.PersonalityEHBA,
		"eHBA-PerfIT":      raidcontroller.PersonalityEHBA,
		"Mixed":            raidcontroller.PersonalityMixed,
		"Unknown":          raidcontroller.PersonalityUnknown,
		"Something new":    raidcontroller.PersonalityUnknown,
	}

	for label, want := range tests {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, want, controllergetter.ParsePersonality(label))
		})
	}
}
