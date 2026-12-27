package logicalvolumegetter_test

import (
	"os"
	"strconv"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/scality/raidmgmt/pkg/domain/entities/logicalvolume"
	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
	"github.com/scality/raidmgmt/pkg/implementation/commandrunner"
	"github.com/scality/raidmgmt/pkg/implementation/logicalvolumegetter"
)

var testDataPath = "./"

func TestLogicalVolumes(t *testing.T) {
	mockRunner := new(MockCommandRunner)

	s := &logicalvolumegetter.SSACLI{
		SSACLI: mockRunner,
	}

	mapMockingStatusNominal := map[string][]byte{
		"1":  mockOutput("logicalvolumes/show/status/1"),
		"2":  mockOutput("logicalvolumes/show/status/2"),
		"3":  mockOutput("logicalvolumes/show/status/3"),
		"4":  mockOutput("logicalvolumes/show/status/4"),
		"5":  mockOutput("logicalvolumes/show/status/5"),
		"6":  mockOutput("logicalvolumes/show/status/6"),
		"7":  mockOutput("logicalvolumes/show/status/7"),
		"8":  mockOutput("logicalvolumes/show/status/8"),
		"9":  mockOutput("logicalvolumes/show/status/9"),
		"10": mockOutput("logicalvolumes/show/status/10"),
		"11": mockOutput("logicalvolumes/show/status/11"),
	}

	tests := []struct {
		name          string
		mockingDetail []byte
		mockingStatus map[string][]byte
		id            int
		expectedError bool
	}{
		{
			name:          "nominal case",
			mockingDetail: mockOutput("logicalvolumes/show/detail/all"),
			mockingStatus: mapMockingStatusNominal,
			id:            0,
			expectedError: false,
		},
		// TODO add more test cases
	}

	for _, tt := range tests {
		mockRunner.On("Run", []string{
			"controller",
			"slot=" + strconv.Itoa(tt.id),
			"logicaldrive",
			"all",
			"show",
			"detail",
		}).Return(tt.mockingDetail, nil)

		mockRunner.On("Run", []string{
			"controller",
			"slot=" + strconv.Itoa(tt.id),
			"show",
			"config",
		}).Return(mockOutput("controller/show/config"), nil)

		metadata := &raidcontroller.Metadata{
			ID: tt.id,
		}

		logicalVolumes, err := s.LogicalVolumes(metadata)

		seen := make(map[string]bool)

		if tt.expectedError {
			assert.Error(t, err)
			assert.Nil(t, logicalVolumes)
		} else {
			assert.NoError(t, err)
			assert.NotEmpty(t, logicalVolumes)
			assert.Len(t, logicalVolumes, 11)
			assert.Equal(t, logicalvolume.RAIDLevel1, logicalVolumes[0].RAIDLevel)
			assert.Equal(t, logicalvolume.RAIDLevel0, logicalVolumes[1].RAIDLevel)

			for _, lv := range logicalVolumes {
				if seen[lv.ID] {
					t.Errorf("Duplicate logical drive: %s", lv.ID)
				} else {
					seen[lv.ID] = true
				}

				t.Logf("Logical Drive %s: %+v", lv.ID, lv)
			}
		}
	}
}

func TestLogicalVolume(t *testing.T) {
	mockRunner := new(MockCommandRunner)

	s := logicalvolumegetter.SSACLI{
		SSACLI: mockRunner,
	}

	tests := []struct {
		name          string
		mockingDetail []byte
		metadata      *logicalvolume.Metadata
		expected      *logicalvolume.LogicalVolume
		expectedError bool
	}{
		{
			name:          "nominal case",
			mockingDetail: mockOutput("logicalvolumes/show/detail/1"),
			metadata: &logicalvolume.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "1",
			},
			expected: &logicalvolume.LogicalVolume{
				Metadata: &logicalvolume.Metadata{
					CtrlMetadata: &raidcontroller.Metadata{
						ID: 0,
					},
					ID: "1",
				},
			},
			expectedError: false,
		},
		// TODO add more test cases
	}

	for _, tt := range tests {
		mockRunner.On("Run", []string{
			"controller",
			"slot=" + strconv.Itoa(tt.metadata.CtrlMetadata.ID),
			"show",
			"config",
		}).Return(mockOutput("controller/show/config"), nil)

		mockRunner.On("Run", []string{
			"controller",
			"slot=" + strconv.Itoa(tt.metadata.CtrlMetadata.ID),
			"logicaldrive",
			tt.metadata.ID,
			"show",
			"detail",
		}).Return(tt.mockingDetail, nil)

		logicalVolume, err := s.LogicalVolume(tt.metadata)

		if tt.expectedError {
			assert.Error(t, err)
			assert.Nil(t, logicalVolume)
		} else {
			assert.NoError(t, err)
			assert.NotNil(t, logicalVolume)

			assert.Equal(t, tt.metadata.ID, logicalVolume.ID)
			assert.Equal(t, tt.metadata.CtrlMetadata.ID, logicalVolume.CtrlMetadata.ID)
		}
	}
}

func mockOutput(filename string) []byte {
	output, err := os.ReadFile(testDataPath + filename + ".txt")
	if err != nil {
		panic(err)
	}

	return output
}

// A Smart Array controller with no logical drive makes "logicaldrive all show
// detail" exit 1, which the runner reports as ErrNoLogicalDrives. The listing is
// then an empty inventory, not a failure, and the controller config is not read.
func TestLogicalVolumesRunnerOutcomes(t *testing.T) {
	tests := []struct {
		name          string
		runnerError   error
		expectedError bool
	}{
		{
			name:          "no logical drive",
			runnerError:   commandrunner.ErrNoLogicalDrives,
			expectedError: false,
		},
		{
			name:          "any other failure",
			runnerError:   errors.New("failed to run ssacli command: exit status 1"),
			expectedError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRunner := new(MockCommandRunner)

			s := &logicalvolumegetter.SSACLI{
				SSACLI: mockRunner,
			}

			mockRunner.On("Run", []string{
				"controller",
				"slot=0",
				"logicaldrive",
				"all",
				"show",
				"detail",
			}).Return(mockOutput("logicalvolumes/show/detail/none"), tt.runnerError)

			logicalVolumes, err := s.LogicalVolumes(&raidcontroller.Metadata{ID: 0})

			if tt.expectedError {
				require.Error(t, err)
				assert.Nil(t, logicalVolumes)

				return
			}

			require.NoError(t, err)
			assert.Empty(t, logicalVolumes)
			mockRunner.AssertNumberOfCalls(t, "Run", 1)
		})
	}
}

// TestLogicalVolumesTwoCards reads the logical drives of each card of a node
// with two HPE SR932i-p Gen11 cards: 15 single-drive RAID0 each.
// The capture has no "show config" output, so the config is empty and the RAID
// level and member drives, read from it, are not checked.
func TestLogicalVolumesTwoCards(t *testing.T) {
	for slot, firstDisk := range map[int]string{2: "/dev/sda", 3: "/dev/sdp"} {
		t.Run(strconv.Itoa(slot), func(t *testing.T) {
			mockRunner := new(MockCommandRunner)
			ctrl := "slot=" + strconv.Itoa(slot)
			mockRunner.On("Run", []string{"controller", ctrl, "logicaldrive", "all", "show", "detail"}).
				Return(mockOutput("logicalvolumes/show/detail/sr932ip_slot"+strconv.Itoa(slot)+"_all"), nil)
			mockRunner.On("Run", []string{"controller", ctrl, "show", "config"}).Return([]byte{}, nil)

			s := &logicalvolumegetter.SSACLI{SSACLI: mockRunner}

			logicalVolumes, err := s.LogicalVolumes(&raidcontroller.Metadata{ID: slot})
			require.NoError(t, err)
			require.Len(t, logicalVolumes, 15)
			assert.Equal(t, firstDisk, logicalVolumes[0].DevicePath)

			for _, lv := range logicalVolumes {
				assert.Equal(t, slot, lv.CtrlMetadata.ID)
				assert.NotEmpty(t, lv.DevicePath)
			}
		})
	}
}

// The "Caching" line of a logical drive sets its cache options. The disabled
// fixture is capture 2 with caching turned off, as `ssacli ... modify caching=disable` shows it.
func TestLogicalVolumeCacheOptions(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		expected *logicalvolume.CacheOptions
	}{
		{
			name:    "caching enabled: controller cache, read and write policies unknown",
			fixture: "logicalvolumes/show/detail/2",
			expected: &logicalvolume.CacheOptions{
				ReadPolicy:  logicalvolume.ReadPolicyUnknown,
				WritePolicy: logicalvolume.WritePolicyUnknown,
				IOPolicy:    logicalvolume.IOPolicyCached,
			},
		},
		{
			name:    "caching disabled: no read ahead, write through, direct",
			fixture: "logicalvolumes/show/detail/2_caching_disabled",
			expected: &logicalvolume.CacheOptions{
				ReadPolicy:  logicalvolume.ReadPolicyNoReadAhead,
				WritePolicy: logicalvolume.WritePolicyWriteThrough,
				IOPolicy:    logicalvolume.IOPolicyDirect,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRunner := new(MockCommandRunner)
			s := logicalvolumegetter.SSACLI{SSACLI: mockRunner}
			metadata := &logicalvolume.Metadata{CtrlMetadata: &raidcontroller.Metadata{ID: 0}, ID: "2"}

			mockRunner.On("Run", []string{"controller", "slot=0", "show", "config"}).
				Return(mockOutput("controller/show/config"), nil)
			mockRunner.On("Run", []string{"controller", "slot=0", "logicaldrive", "2", "show", "detail"}).
				Return(mockOutput(tt.fixture), nil)

			lv, err := s.LogicalVolume(metadata)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, lv.CacheOptions)
		})
	}
}

// Every logical drive of a real capture gets cache options.
func TestLogicalVolumesCacheOptionsFromCapture(t *testing.T) {
	lvs, err := logicalvolumegetter.ParseLogicalVolumesForTest(mockOutput("logicalvolumes/show/detail/sr932ip_slot3_all"))
	require.NoError(t, err)
	require.NotEmpty(t, lvs)

	for _, lv := range lvs {
		require.NotNil(t, lv.CacheOptions, "logical drive %s", lv.ID)
		assert.Equal(t, logicalvolume.IOPolicyCached, lv.CacheOptions.IOPolicy, "logical drive %s", lv.ID)
	}
}
