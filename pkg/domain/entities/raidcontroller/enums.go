package raidcontroller

// Personality is the operating mode of a RAID controller card. The empty value
// means that the controller does not report it.
type Personality string

const (
	// PersonalityUnknown is a reported personality that the library does not model.
	PersonalityUnknown Personality = "unknown"
	PersonalityRAID    Personality = "raid"
	PersonalityHBA     Personality = "hba"
	// PersonalityEHBA is the enhanced HBA mode of Broadcom and Dell cards.
	PersonalityEHBA Personality = "ehba"
	PersonalityJBOD Personality = "jbod"
	// PersonalityMixed is the mode of HPE cards that serve RAID volumes and
	// pass-through drives at the same time.
	PersonalityMixed Personality = "mixed"
)
