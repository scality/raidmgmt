package controllergetter_test

import (
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
	"github.com/scality/raidmgmt/pkg/implementation/controllergetter"
	"github.com/scality/raidmgmt/pkg/utils"
)

type MockCommandRunner struct {
	mock.Mock
}

func (m *MockCommandRunner) Run(args []string) ([]byte, error) {
	arguments := m.Called(args)

	return arguments.Get(0).([]byte), arguments.Error(1)
}

var testDataPath = "./"

func mockOutput(filename string) []byte {
	output, err := os.ReadFile(testDataPath + filename + ".txt")
	if err != nil {
		panic(err)
	}

	return output
}

// TestControllers tests the Controllers method.
func TestControllers(t *testing.T) {
	mockRunner := new(MockCommandRunner)

	s := &controllergetter.SSACLI{
		SSACLI: mockRunner,
	}

	tests := []struct {
		name          string
		mocking       []byte
		expectedError bool
	}{
		{
			name:          "nominal case",
			mocking:       mockOutput("controller/show/all_detail"),
			expectedError: false,
		},
		// TODO add more test cases
	}

	for _, tt := range tests {
		mockRunner.On("Run", []string{"controller", "all", "show", "detail"}).Return(tt.mocking, nil)

		controllers, err := s.Controllers()
		if tt.expectedError {
			assert.Error(t, err)
			assert.Nil(t, controllers)
		} else {
			assert.NoError(t, err)
			assert.NotEmpty(t, controllers)

			for _, controller := range controllers {
				assert.NotEmpty(t, controller.Name)
				assert.NotEmpty(t, controller.Serial)
			}

			for _, controller := range controllers {
				t.Logf("Controller %d: %+v", controller.ID, controller)
			}
		}
	}
}

func TestController(t *testing.T) {
	mockRunner := new(MockCommandRunner)

	s := &controllergetter.SSACLI{
		SSACLI: mockRunner,
	}

	tests := []struct {
		name          string
		mocking       []byte
		id            int
		expectedError bool
	}{
		{
			name:          "nominal case",
			mocking:       mockOutput("controller/show/slot_0"),
			id:            0,
			expectedError: false,
		},
		// TODO add more test cases
	}

	for _, tt := range tests {
		mockRunner.On("Run", []string{"controller", "slot=" + strconv.Itoa(tt.id), "show", "detail"}).Return(tt.mocking, nil)

		metadata := &raidcontroller.Metadata{
			ID: tt.id,
		}

		controller, err := s.Controller(metadata)
		if tt.expectedError {
			assert.Error(t, err)
			assert.Nil(t, controller)
		} else {
			assert.NoError(t, err)
			assert.NotNil(t, controller)

			assert.Equal(t, metadata.ID, controller.ID)
			assert.Equal(t, "P816i-a SR Gen10", controller.Name)
			assert.Equal(t, "PWXLA0CRHF10FM", controller.Serial)
			assert.Equal(t, uint64(4<<30), *controller.CacheSize)
			assert.True(t, *controller.HasBattery)
			assert.Equal(t, raidcontroller.PersonalityMixed, controller.Personality)
		}
	}
}

// TestControllersTwoCards checks that each card of a node with two Smart
// Array cards is parsed on its own.
func TestControllersTwoCards(t *testing.T) {
	mockRunner := new(MockCommandRunner)
	mockRunner.On("Run", []string{"controller", "all", "show", "detail"}).
		Return(mockOutput("controller/show/sr932ip_all_detail"), nil)

	s := &controllergetter.SSACLI{SSACLI: mockRunner}

	controllers, err := s.Controllers()
	assert.NoError(t, err)

	cacheSize := uint64(8 << 30)
	hasBattery := true

	assert.Equal(t, []*raidcontroller.RAIDController{
		{
			Metadata: &raidcontroller.Metadata{ID: 2}, Name: "SR932i-p Gen11", Serial: "SIMC0001",
			CacheSize: &cacheSize, HasBattery: &hasBattery, Personality: raidcontroller.PersonalityMixed,
		},
		{
			Metadata: &raidcontroller.Metadata{ID: 3}, Name: "SR932i-p Gen11", Serial: "SIMC0002",
			CacheSize: &cacheSize, HasBattery: &hasBattery, Personality: raidcontroller.PersonalityMixed,
		},
	}, controllers)
}

// TestControllerHardwareFacts uses blocks written by hand: no capture of a card
// without battery or without cache exists.
func TestControllerHardwareFacts(t *testing.T) {
	noBattery := false
	cacheSize := uint64(512 * utils.MB)

	tests := map[string]struct {
		lines string
		want  raidcontroller.RAIDController
	}{
		"no battery": {
			lines: "   Battery/Capacitor Count: 0\n",
			want:  raidcontroller.RAIDController{HasBattery: &noBattery},
		},
		"cache size with a unit": {
			lines: "   Total Cache Size: 512 MB\n",
			want:  raidcontroller.RAIDController{CacheSize: &cacheSize},
		},
		"no cache board": {
			lines: "   Cache Board Present: False\n   Controller Mode: HBA\n   Pending Controller Mode: RAID\n",
			want:  raidcontroller.RAIDController{Personality: raidcontroller.PersonalityHBA},
		},
		"unreadable values": {
			lines: "   Total Cache Size: N/A\n   Battery/Capacitor Count: N/A\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			mockRunner := new(MockCommandRunner)
			mockRunner.On("Run", []string{"controller", "slot=0", "show", "detail"}).
				Return([]byte("\nSmart HBA H240ar in Slot 0 (Embedded)\n   Slot: 0\n"+tt.lines), nil)

			s := &controllergetter.SSACLI{SSACLI: mockRunner}

			controller, err := s.Controller(&raidcontroller.Metadata{ID: 0})
			assert.NoError(t, err)
			assert.Equal(t, tt.want.CacheSize, controller.CacheSize)
			assert.Equal(t, tt.want.HasBattery, controller.HasBattery)
			assert.Equal(t, tt.want.Personality, controller.Personality)
		})
	}
}

// TestControllerName checks the name read from the header line of each
// controller family, and that an indented line naming a slot does not
// replace it.
func TestControllerName(t *testing.T) {
	tests := map[string]string{
		"HPE Smart Array P816i-a SR Gen10 in Slot 0 (Embedded)": "P816i-a SR Gen10",
		"HPE SR932i-p Gen11 in Slot 0":                          "SR932i-p Gen11",
		"HP Smart Array P440ar in Slot 0 (Embedded)":            "P440ar",
		"Smart HBA H240ar in Slot 0 (Embedded)":                 "Smart HBA H240ar",
	}

	for header, want := range tests {
		t.Run(want, func(t *testing.T) {
			mockRunner := new(MockCommandRunner)
			mockRunner.On("Run", []string{"controller", "slot=0", "show", "detail"}).
				Return([]byte("\n"+header+"\n   Slot: 0\n   Secondary Boot Volume: Drive in Slot 3\n"), nil)

			s := &controllergetter.SSACLI{SSACLI: mockRunner}

			controller, err := s.Controller(&raidcontroller.Metadata{ID: 0})
			assert.NoError(t, err)
			assert.Equal(t, want, controller.Name)
		})
	}
}

// TestControllersNoHeader checks that an output without any controller
// header gives no controller, rather than an empty one in slot 0.
func TestControllersNoHeader(t *testing.T) {
	for name, output := range map[string]string{
		"empty": "",
		"noise": "\nWarning: something unexpected\n   Slot: 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			mockRunner := new(MockCommandRunner)
			mockRunner.On("Run", []string{"controller", "all", "show", "detail"}).Return([]byte(output), nil)

			s := &controllergetter.SSACLI{SSACLI: mockRunner}

			controllers, err := s.Controllers()
			assert.NoError(t, err)
			assert.Empty(t, controllers)
		})
	}
}
