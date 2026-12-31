package raidcontroller

import "github.com/pkg/errors"

type (
	// RAIDController represents a RAID controller card.
	RAIDController struct {
		*Metadata // Metadata of the RAID controller card

		Name            string // Name of the RAID controller card
		Serial          string // Serial number of the RAID controller card
		IsJBODSupported bool   // Can the RAID controller card be set in JBOD mode
		IsJBODEnabled   bool   // Is the RAID controller card in JBOD mode

		// The fields below stay empty when the controller does not report them.

		CacheSize   *uint64     // Size of the onboard cache memory in bytes
		HasBattery  *bool       // Is a battery or a capacitor protecting the cache present
		Personality Personality // Operating mode of the RAID controller card
	}

	// Metadata represents the metadata of a RAID controller card.
	Metadata struct {
		ID int // ID of the RAID controller card
	}
)

// Validate validates the Metadata instance.
func (m *Metadata) Validate() error {
	if m == nil {
		return errors.New("metadata is nil")
	}

	if m.ID < 0 {
		return errors.New("id is negative")
	}

	return nil
}
