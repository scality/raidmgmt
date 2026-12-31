package megaraid

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
)

// TestSetHardwareFacts uses payloads written by hand: no capture of a card
// without battery or without cache exists.
func TestSetHardwareFacts(t *testing.T) {
	t.Parallel()

	const supportedBBU = `"Supported Adapter Operations":{"BBU":"Yes"}`

	size := func(v uint64) *uint64 { return &v }
	battery := func(v bool) *bool { return &v }

	tests := []struct {
		name    string
		payload string
		want    raidcontroller.RAIDController
	}{
		{
			name: "battery absent",
			payload: `{"Status":{"Current Personality":"JBOD-Mode "},` + supportedBBU +
				`,"HwCfg":{"BBU":"Absent","On Board Memory Size":"0MB"}}`,
			want: raidcontroller.RAIDController{
				CacheSize:   size(0),
				HasBattery:  battery(false),
				Personality: raidcontroller.PersonalityJBOD,
			},
		},
		{
			name:    "size with a space before the unit",
			payload: `{"HwCfg":{"On Board Memory Size":"2 GB"}}`,
			want:    raidcontroller.RAIDController{CacheSize: size(2 << 30)},
		},
		{
			name:    "unreadable values",
			payload: `{"HwCfg":{"BBU":"N/A","On Board Memory Size":"N/A"}}`,
		},
		{
			name:    "facts not reported",
			payload: `{` + supportedBBU + `,"HwCfg":{}}`,
		},
		{
			name:    "sections missing",
			payload: `{` + supportedBBU + `}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got raidcontroller.RAIDController

			setHardwareFacts(&got, json.RawMessage(tt.payload))
			require.Equal(t, tt.want, got)
		})
	}
}
