package physicaldrivegetter

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/scality/raidmgmt/pkg/domain/entities/physicaldrive"
	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
)

type MockCommandRunner struct {
	mock.Mock
}

var testDataPath = "./"

func (m *MockCommandRunner) Run(args []string) ([]byte, error) {
	arguments := m.Called(args)

	return arguments.Get(0).([]byte), arguments.Error(1)
}

func TestSSACLIPhysicalDrives(t *testing.T) {
	mockRunner := new(MockCommandRunner)

	s := &SSACLI{
		SSACLI: mockRunner,
		LSBLK:  mockRunner,
	}

	tests := []struct {
		name          string
		mocking       []byte
		id            int
		expectedError bool
	}{
		{
			name:          "nominal case",
			mocking:       mockOutput("physicaldrives/all_detail"),
			id:            0,
			expectedError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setup command runner expectations
			mockRunner.On("Run", []string{
				"controller",
				"slot=" + strconv.Itoa(tt.id),
				"physicaldrive",
				"all",
				"show",
				"detail",
			}).Return(tt.mocking, nil)

			// Mock the lsblk call for disk device path
			lsblkOutput := []byte(`{"blockdevices": [
  {"name": "/dev/sda", "rota": "0", "size": "858993459200", "type": "disk", "tran": "sata", "mountpoint": null, "fstype": null, "parttype": null, "pkname": null}
]}`)
			mockRunner.On("Run", mock.AnythingOfType("[]string")).Return(lsblkOutput, nil)

			metadata := &raidcontroller.Metadata{
				ID: tt.id,
			}

			physicalDrives, err := s.PhysicalDrives(metadata)

			if tt.expectedError {
				assert.Error(t, err)
				assert.Nil(t, physicalDrives)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, physicalDrives)
				assert.Len(t, physicalDrives, 14)

				seen := make(map[string]bool)

				for _, pd := range physicalDrives {
					assert.NotEmpty(t, pd.Serial)
					assert.NotEmpty(t, pd.Model)
					assert.NotEmpty(t, pd.Vendor)

					if seen[pd.Serial] {
						t.Errorf("Duplicate physical drive: %s", pd.Serial)
					} else {
						seen[pd.Serial] = true
					}
				}
			}
		})
	}
}

func TestSSCALIPhysicalDrive(t *testing.T) {
	mockRunner := new(MockCommandRunner)

	s := &SSACLI{
		SSACLI: mockRunner,
		LSBLK:  mockRunner,
	}

	tests := []struct {
		name          string
		mocking       []byte
		metadata      *physicaldrive.Metadata
		expected      *physicaldrive.PhysicalDrive
		expectedError bool
	}{
		{
			name:    "nominal case",
			mocking: mockOutput("physicaldrives/4I.6.1_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "4I:6:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Metadata: &physicaldrive.Metadata{
					CtrlMetadata: &raidcontroller.Metadata{
						ID: 0,
					},
					ID: "4I:6:1",
				},
				Slot: &physicaldrive.Slot{
					Port:      "4I",
					Enclosure: "6",
					Bay:       "1",
				},
				Vendor: "HPE",
				Model:  "MO000800JXBEV",
				Serial: "W2X0751Y",
				Size:   858993459200,
				Status: physicaldrive.PDStatusUsed,
			},
			expectedError: false,
		},
		// TODO add more test cases
	}

	for _, tt := range tests {
		mockRunner.On("Run", []string{
			"controller",
			"slot=" + strconv.Itoa(tt.metadata.CtrlMetadata.ID),
			"physicaldrive",
			tt.metadata.ID,
			"show",
			"detail",
		}).Return(tt.mocking, nil)

		lsblkOutput := []byte(`{"blockdevices": [
  {"name": "/dev/sda", "rota": "0", "size": "858993459200", "type": "disk", "tran": "sata", "mountpoint": null, "fstype": null, "parttype": null, "pkname": null}
]}`)
		mockRunner.On("Run", mock.AnythingOfType("[]string")).Return(lsblkOutput, nil)

		metadata := &physicaldrive.Metadata{
			CtrlMetadata: &raidcontroller.Metadata{
				ID: tt.metadata.CtrlMetadata.ID,
			},
			ID: "4I:6:1",
		}

		physicalDrive, err := s.PhysicalDrive(metadata)

		if tt.expectedError {
			assert.Error(t, err)
			assert.Nil(t, physicalDrive)
		} else {
			assert.NoError(t, err)
			assert.NotEmpty(t, physicalDrive)

			assert.Equal(t, tt.expected.ID, physicalDrive.ID)
			assert.Equal(t, tt.expected.Serial, physicalDrive.Serial)
			assert.Equal(t, tt.expected.Model, physicalDrive.Model)
			assert.Equal(t, tt.expected.Vendor, physicalDrive.Vendor)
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

func TestSSACLIPhysicalDriveStatus(t *testing.T) {
	// lsblk on a drive that carries nothing: no mountpoint, no filesystem, no
	// partition type.
	emptyDevice := []byte(`{"blockdevices": [
  {"name": "/dev/sda", "rota": "0", "size": "858993459200", "type": "disk", "tran": "sata", "mountpoint": null, "fstype": null, "parttype": null, "pkname": null}
]}`)

	tests := []struct {
		name              string
		mocking           []byte
		lsblk             []byte
		metadata          *physicaldrive.Metadata
		expected          *physicaldrive.PhysicalDrive
		expectedAvailable bool
		expectedError     bool
	}{
		{
			// ssacli answers "Status: OK" for a healthy drive whether or not it
			// belongs to an array, so "Drive Type: Unassigned Drive" is what
			// makes the drive available. Without it every drive came back used
			// and CreateLV rejected every request with "unavailable drives".
			name:    "unassigned drive is available",
			mocking: mockOutput("physicaldrives/1I.1.1_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "1I:1:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusUnassignedGood,
				Reason: "OK",
			},
			expectedAvailable: true,
			expectedError:     false,
		},
		{
			// A drive serving an array stays used.
			name:    "data drive is used",
			mocking: mockOutput("physicaldrives/4I.6.1_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "4I:6:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusUsed,
				Reason: "OK",
			},
			expectedAvailable: false,
			expectedError:     false,
		},
		{
			// ssacli keeps serving a drive it reports as degrading, so a free one
			// is available and the raw label travels in Reason. Refusing to
			// build on it belongs to the caller, which gates it behind
			// --tolerate-predictive-failure.
			name:    "a degrading drive that is free stays available",
			mocking: mockOutput("physicaldrives/predictive_failure_unassigned_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "1I:1:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusUnassignedGood,
				Reason: "Predictive Failure",
			},
			expectedAvailable: true,
			expectedError:     false,
		},
		{
			// A free drive that still carries data is used: the lsblk verdict
			// wins over "Unassigned Drive", whatever the order of the fields.
			name:    "unassigned drive carrying a filesystem is used",
			mocking: mockOutput("physicaldrives/1I.1.1_detail"),
			lsblk: []byte(`{"blockdevices": [
  {"name": "/dev/sda", "rota": "0", "size": "858993459200", "type": "disk", "tran": "sata", "mountpoint": null, "fstype": "xfs", "parttype": null, "pkname": null}
]}`),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "1I:1:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusUsed,
				Reason: "OK",
			},
			expectedAvailable: false,
			expectedError:     false,
		},
		{
			// "Unassigned Drive" never promotes a drive ssacli called failed.
			name:    "failed unassigned drive stays failed",
			mocking: mockOutput("physicaldrives/failed_unassigned_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "1I:1:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusFailed,
				Reason: "Failed",
			},
			expectedAvailable: false,
			expectedError:     false,
		},
		{
			// A failed drive as a real P816i-a in Mixed mode prints it, with
			// "Interface Type: Unknown" and "Drive Type: Unsupported for
			// RAID/Hidden from the OS Drive": it is failed, and must not abort
			// the inventory of the whole controller.
			name:    "failed drive printed by a real controller",
			mocking: mockOutput("physicaldrives/failed_mixed_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "1I:1:1",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusFailed,
				Reason: "Failed",
			},
			expectedAvailable: false,
			expectedError:     false,
		},
		{
			// "Predictive Failure" must not abort the inventory: the drive is
			// still online and serving its array, so it is surfaced as used
			// with the raw ssacli label kept in Reason.
			name:    "predictive failure",
			mocking: mockOutput("physicaldrives/predictive_failure_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "3I:3:2",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusUsed,
				Reason: "Predictive Failure",
			},
			expectedAvailable: false,
			expectedError:     false,
		},
		{
			// An unmodeled status (here "Rebuilding") soft-fails to
			// PDStatusUnknown rather than returning an error, so a future
			// ssacli label can never again take down the whole inventory call.
			name:    "unknown status soft-fails",
			mocking: mockOutput("physicaldrives/unknown_status_detail"),
			metadata: &physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{
					ID: 0,
				},
				ID: "3I:3:2",
			},
			expected: &physicaldrive.PhysicalDrive{
				Status: physicaldrive.PDStatusUnknown,
				Reason: "Rebuilding",
			},
			expectedAvailable: false,
			expectedError:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockRunner := new(MockCommandRunner)

			s := &SSACLI{
				SSACLI: mockRunner,
				LSBLK:  mockRunner,
			}

			mockRunner.On("Run", []string{
				"controller",
				"slot=" + strconv.Itoa(tt.metadata.CtrlMetadata.ID),
				"physicaldrive",
				tt.metadata.ID,
				"show",
				"detail",
			}).Return(tt.mocking, nil)

			lsblkOutput := tt.lsblk
			if lsblkOutput == nil {
				lsblkOutput = emptyDevice
			}

			mockRunner.On("Run", mock.AnythingOfType("[]string")).Return(lsblkOutput, nil)

			physicalDrive, err := s.PhysicalDrive(tt.metadata)

			if tt.expectedError {
				assert.Error(t, err)
				assert.Nil(t, physicalDrive)
			} else {
				assert.NoError(t, err)
				assert.NotEmpty(t, physicalDrive)
				assert.Equal(t, tt.expected.Status, physicalDrive.Status)
				assert.Equal(t, tt.expected.Reason, physicalDrive.Reason)
				assert.Equal(t, tt.expectedAvailable, physicalDrive.IsAvailable())
			}
		})
	}
}

// TestSSACLIParsePDLineDiskNameLsblkFailure checks that a failed or pulled
// drive whose device node has disappeared makes the lsblk lookup fail. That
// lookup only refines the status, so it must not abort discovery for the
// whole controller: the drive keeps the status ssacli already reported, and
// loses its device path, which the kernel can reuse for another disk. A
// failure on a device that exists, such as lsblk missing, is still an error.
func TestSSACLIParsePDLineDiskNameLsblkFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		deviceExists bool
		wantErr      string
	}{
		{name: "device node gone", deviceExists: false},
		{name: "device node present", deviceExists: true, wantErr: "failed to inspect block device /dev/sdz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mockRunner := new(MockCommandRunner)
			mockRunner.On("Run", mock.AnythingOfType("[]string")).
				Return([]byte(nil), errors.New("lsblk: executable file not found"))

			s := &SSACLI{LSBLK: mockRunner, deviceExists: func(path string) bool {
				assert.Equal(t, "/dev/sdz", path)

				return tt.deviceExists
			}}

			pd := &physicaldrive.PhysicalDrive{
				Metadata: &physicaldrive.Metadata{CtrlMetadata: &raidcontroller.Metadata{}},
				Slot:     &physicaldrive.Slot{},
			}
			facts := &ssacliDriveFacts{status: "Failed"}

			err := s.parsePDLine(pd, facts, "   Disk Name: /dev/sdz")

			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Empty(t, pd.DevicePath)
			assert.True(t, facts.blockDeviceUnknown)
			assert.Equal(t, physicaldrive.PDStatusFailed, facts.pdStatus())
		})
	}
}

// TestSSACLIPDStatusBlockDeviceUnknown checks that a drive whose device could
// not be inspected is never offered as free: it may carry data.
func TestSSACLIPDStatusBlockDeviceUnknown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		facts ssacliDriveFacts
		want  physicaldrive.PDStatus
	}{
		{
			name:  "free drive, device inspected and empty",
			facts: ssacliDriveFacts{status: "OK", driveType: "Unassigned Drive"},
			want:  physicaldrive.PDStatusUnassignedGood,
		},
		{
			name:  "free drive, device not inspected",
			facts: ssacliDriveFacts{status: "OK", driveType: "Unassigned Drive", blockDeviceUnknown: true},
			want:  physicaldrive.PDStatusUnknown,
		},
		{
			name:  "array member, device not inspected",
			facts: ssacliDriveFacts{status: "OK", driveType: "Data Drive", blockDeviceUnknown: true},
			want:  physicaldrive.PDStatusUsed,
		},
		{
			name:  "failed drive, device not inspected",
			facts: ssacliDriveFacts{status: "Failed", driveType: "Unassigned Drive", blockDeviceUnknown: true},
			want:  physicaldrive.PDStatusFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.facts.pdStatus())
		})
	}
}

// TestSSACLIDiskType checks the type of a drive from its "Interface Type",
// with "Rotational Speed" deciding when the interface type is unknown, as for
// a failed drive, whatever the order of the two lines.
func TestSSACLIDiskType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		want  physicaldrive.DiskType
	}{
		{name: "SAS HDD", lines: []string{"Interface Type: SAS", "Rotational Speed: 7200"}, want: physicaldrive.DiskTypeHDD},
		{name: "SAS SSD", lines: []string{"Interface Type: Solid State SAS"}, want: physicaldrive.DiskTypeSSD},
		{name: "failed HDD", lines: []string{"Interface Type: Unknown", "Rotational Speed: 7200"}, want: physicaldrive.DiskTypeHDD},
		{name: "failed HDD, speed first", lines: []string{"Rotational Speed: 7200", "Interface Type: Unknown"}, want: physicaldrive.DiskTypeHDD},
		{name: "unknown interface, no speed", lines: []string{"Interface Type: Unknown"}, want: physicaldrive.DiskTypeUnknown},
		{name: "unknown interface, speed not a number", lines: []string{"Interface Type: Unknown", "Rotational Speed: Unknown"}, want: physicaldrive.DiskTypeUnknown},
		{name: "SSD with a speed of 0", lines: []string{"Interface Type: Solid State SAS", "Rotational Speed: 0"}, want: physicaldrive.DiskTypeSSD},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pd := &physicaldrive.PhysicalDrive{
				Metadata: &physicaldrive.Metadata{CtrlMetadata: &raidcontroller.Metadata{}},
				Slot:     &physicaldrive.Slot{},
			}
			facts := &ssacliDriveFacts{}

			for _, line := range tt.lines {
				require.NoError(t, (&SSACLI{}).parsePDLine(pd, facts, "         "+line))
			}

			assert.Equal(t, tt.want, pd.Type)
		})
	}
}

// TestSSACLIFailedDriveOfARealController checks the failed drive block of a
// real P816i-a in Mixed mode, verbatim: it is reported failed, and still an
// HDD, so that consumers keeping HDDs only do not drop it.
func TestSSACLIFailedDriveOfARealController(t *testing.T) {
	t.Parallel()

	pd, err := (&SSACLI{}).parsePhysicalDrive(mockOutput("physicaldrives/failed_mixed_detail"))
	require.NoError(t, err)
	assert.Equal(t, "1I:1:1", pd.ID)
	assert.Equal(t, physicaldrive.PDStatusFailed, pd.Status)
	assert.Equal(t, physicaldrive.DiskTypeHDD, pd.Type)
}

// TestSSACLIPhysicalDrivesSRSeries reads the drives of one card of a node
// with two HPE SR932i-p Gen11 cards. The capture has no output for
// the other card.
func TestSSACLIPhysicalDrivesSRSeries(t *testing.T) {
	mockRunner := new(MockCommandRunner)
	mockRunner.On("Run", []string{"controller", "slot=2", "physicaldrive", "all", "show", "detail"}).
		Return(mockOutput("physicaldrives/sr932ip_slot2_all_detail"), nil)
	mockRunner.On("Run", mock.AnythingOfType("[]string")).Return([]byte(`{"blockdevices": []}`), nil)

	s := &SSACLI{SSACLI: mockRunner, LSBLK: mockRunner}

	physicalDrives, err := s.PhysicalDrives(&raidcontroller.Metadata{ID: 2})
	require.NoError(t, err)
	require.Len(t, physicalDrives, 15)

	for _, pd := range physicalDrives {
		assert.Equal(t, 2, pd.CtrlMetadata.ID)
		assert.Regexp(t, `^2:1:\d+$`, pd.Slot)
		assert.Equal(t, physicaldrive.DiskTypeHDD, pd.Type)
		assert.Equal(t, physicaldrive.PDStatusUsed, pd.Status)
	}
}

// TestSSACLIHotSpare rewrites the drive type of a captured drive. No capture of
// a spare exists in testdata: "Spare Drive" comes from a published hpssacli output,
// "active spare Drive" is assumed.
func TestSSACLIHotSpare(t *testing.T) {
	for driveType, expected := range map[string]bool{
		"Spare Drive":        true,
		"active spare Drive": true,
		"Data Drive":         false,
		"Unassigned Drive":   false,
	} {
		t.Run(driveType, func(t *testing.T) {
			output := bytes.Replace(mockOutput("physicaldrives/1I.1.1_detail"),
				[]byte("Drive Type: Unassigned Drive"), []byte("Drive Type: "+driveType), 1)

			ssacli := new(MockCommandRunner)
			ssacli.On("Run", mock.Anything).Return(output, nil)

			lsblk := new(MockCommandRunner)
			lsblk.On("Run", mock.Anything).Return([]byte(`{"blockdevices":[{"name":"/dev/sda"}]}`), nil)

			s := &SSACLI{SSACLI: ssacli, LSBLK: lsblk}

			drive, err := s.PhysicalDrive(&physicaldrive.Metadata{
				CtrlMetadata: &raidcontroller.Metadata{ID: 0},
				ID:           "1I:1:1",
			})
			assert.NoError(t, err)
			assert.Equal(t, expected, drive.HotSpare)
		})
	}
}
