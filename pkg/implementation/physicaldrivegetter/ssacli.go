package physicaldrivegetter

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/pkg/errors"

	"github.com/scality/raidmgmt/pkg/domain/entities/physicaldrive"
	"github.com/scality/raidmgmt/pkg/domain/entities/raidcontroller"
	"github.com/scality/raidmgmt/pkg/domain/ports"
	"github.com/scality/raidmgmt/pkg/implementation/commandrunner"
	"github.com/scality/raidmgmt/pkg/utils"
)

// ssacliStatusOK is the only ssacli "Status:" value that says a drive is
// healthy. Every other label means degraded, failing, or a state this parser
// does not model.
const ssacliStatusOK = "OK"

const (
	ssacliSlotRegexpPattern          = `Slot (\d+)`
	ssacliPhysicalDriveRegexpPattern = `physicaldrive\s+(.+)`
)

type SSACLI struct {
	SSACLI commandrunner.CommandRunner
	LSBLK  commandrunner.CommandRunner

	// deviceExists tells whether a device node exists; nil uses the
	// filesystem. It is set by tests.
	deviceExists func(path string) bool
}

// ssacliDriveFacts holds the raw facts that decide a drive status. They
// are collected while parsing and turned into a PDStatus once the whole block
// has been read, because the order of the ssacli fields is not a contract:
// deciding line by line let whichever field came last win.
type ssacliDriveFacts struct {
	status          string // raw "Status:" label
	driveType       string // raw "Drive Type:" label
	blockDeviceUsed bool   // the device carries a filesystem, a partition or a mount
	// blockDeviceUnknown is set when the device could not be inspected, so
	// whether it carries data is unknown.
	blockDeviceUnknown bool
}

var (
	_ ports.PhysicalDrivesGetter = &SSACLI{}

	ssacliSlotRegexp          = regexp.MustCompile(ssacliSlotRegexpPattern)
	ssacliPhysicalDriveRegexp = regexp.MustCompile(ssacliPhysicalDriveRegexpPattern)

	// ssacliStatusMap maps known ssacli "Status:" values to a PDStatus. Any
	// value not in the map is treated as PDStatusUnknown by parseSSACLIStatus
	// so the parser keeps working when ssacli reports a status we don't model
	// (e.g. "Predictive Failure", "Rebuilding", or a future label). A
	// "Predictive Failure" drive is still online and serving its array, so it
	// is mapped to PDStatusUsed and the install is allowed to continue.
	//nolint:gochecknoglobals // small lookup table.
	ssacliStatusMap = map[string]physicaldrive.PDStatus{
		ssacliStatusOK:       physicaldrive.PDStatusUsed,
		"Failed":             physicaldrive.PDStatusFailed,
		"Offline":            physicaldrive.PDStatusFailed,
		"Predictive Failure": physicaldrive.PDStatusUsed,
	}
)

// NewSSACLI creates a new SSACLI instance.
func NewSSACLI(
	ssacli *commandrunner.SSACLI,
	lsblk *commandrunner.LSBLK,
) *SSACLI {
	return &SSACLI{
		SSACLI: ssacli,
		LSBLK:  lsblk,
	}
}

// PhysicalDrives returns all physical drives for a given controller.
func (s *SSACLI) PhysicalDrives(metadata *raidcontroller.Metadata) (
	[]*physicaldrive.PhysicalDrive,
	error,
) {
	args := []string{
		"controller",
		"slot=" + strconv.Itoa(metadata.ID),
		"physicaldrive",
		"all",
		"show",
		"detail",
	}

	output, err := s.SSACLI.Run(args)
	if err != nil {
		return nil, errors.Wrap(err, "failed to show all physical drives details")
	}

	physicalDrives, err := s.parsePhysicalDrives(output)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse physical drives details")
	}

	return physicalDrives, nil
}

// PhysicalDrive returns a physical drive for a given metadata.
func (s *SSACLI) PhysicalDrive(metadata *physicaldrive.Metadata) (
	*physicaldrive.PhysicalDrive,
	error,
) {
	args := []string{
		"controller",
		"slot=" + strconv.Itoa(metadata.CtrlMetadata.ID),
		"physicaldrive",
		metadata.ID,
		"show",
		"detail",
	}

	output, err := s.SSACLI.Run(args)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to show details for physical drive %s", metadata.ID)
	}

	controllerID, err := parseControllerID(output)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse controller ID")
	}

	physicalDrive, err := s.parsePhysicalDrive(output)
	if err != nil {
		return nil, errors.Wrapf(err, "failed to parse physical drive %s", metadata.ID)
	}

	physicalDrive.CtrlMetadata.ID = controllerID

	return physicalDrive, nil
}

// parsePhysicalDrives parses the output of the physicaldrive command and
// returns a list of PhysicalDrive entities.
func (s *SSACLI) parsePhysicalDrives(output []byte) ([]*physicaldrive.PhysicalDrive, error) {
	blocks := utils.SplitOutput(ssacliPhysicalDriveRegexp, output)

	physicalDrives := make([]*physicaldrive.PhysicalDrive, 0, len(blocks))

	controllerID, err := parseControllerID(output)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse controller ID")
	}

	for _, block := range blocks {
		physicalDrive, err := s.parsePhysicalDrive(block)
		if err != nil {
			return nil, errors.Wrapf(err, "failed to parse physical drive: %s", block)
		}

		physicalDrive.CtrlMetadata.ID = controllerID

		physicalDrives = append(physicalDrives, physicalDrive)
	}

	return physicalDrives, nil
}

// parseControllerID parses the controller ID from the output of the physicaldrive command.
func parseControllerID(output []byte) (int, error) {
	match := ssacliSlotRegexp.FindSubmatch(output)

	if match == nil {
		return 0, errors.New("controller ID not found")
	}

	controllerID, err := strconv.Atoi(string(match[1]))
	if err != nil {
		return 0, errors.Wrap(err, "failed to convert controller ID to integer")
	}

	return controllerID, nil
}

// pdStatus turns the collected facts into a PDStatus, in the storcli2 getter's
// spirit: decide from the raw values rather than from a partially filled entity.
func (f ssacliDriveFacts) pdStatus() physicaldrive.PDStatus {
	// A device carrying data is in use whatever ssacli says about its array
	// membership.
	if f.blockDeviceUsed {
		return physicaldrive.PDStatusUsed
	}

	// ssacli answers "Status: OK" for a healthy drive whether or not it belongs
	// to an array, and reports a degrading one as "Predictive Failure" without
	// taking it out of service. Both map to PDStatusUsed, so "Drive Type:
	// Unassigned Drive" is the only field telling the drive is free, and a drive
	// ssacli still serves is available once it is free. The SMART warning
	// travels in Reason: whether to build on such a drive is the caller's
	// policy, not this library's, and the wrapper gates it behind
	// --tolerate-predictive-failure. "Failed", "Offline" and a label this parser
	// does not model keep the status they map to.
	if parseSSACLIStatus(f.status) == physicaldrive.PDStatusUsed &&
		strings.Contains(f.driveType, "Unassigned") {
		// A free drive whose device could not be inspected may still carry
		// data: never offer it for a new volume.
		if f.blockDeviceUnknown {
			return physicaldrive.PDStatusUnknown
		}

		return physicaldrive.PDStatusUnassignedGood
	}

	return parseSSACLIStatus(f.status)
}

// parsePhysicalDrive parses a physical drive block and returns a PhysicalDrive entity.
func (s *SSACLI) parsePhysicalDrive(block []byte) (*physicaldrive.PhysicalDrive, error) {
	// Create the PhysicalDrive entity
	physicalDrive := &physicaldrive.PhysicalDrive{
		Metadata: &physicaldrive.Metadata{
			CtrlMetadata: &raidcontroller.Metadata{},
		},
		Slot: &physicaldrive.Slot{},
	}

	facts := &ssacliDriveFacts{}

	// Split the block into lines and parse each line
	for line := range strings.SplitSeq(string(block), "\n") {
		if err := s.parsePDLine(physicalDrive, facts, line); err != nil {
			return nil, errors.Wrapf(err, "failed to parse line of physical drive: %s",
				strings.TrimSpace(line),
			)
		}
	}

	physicalDrive.Status = facts.pdStatus()
	// A spare is a "Spare Drive". Match the word in any case: ssacli has other
	// kinds of spares, and their labels are not known.
	physicalDrive.HotSpare = strings.Contains(strings.ToLower(facts.driveType), "spare")
	// Reason keeps the raw ssacli label so a caller can react to a status this
	// parser maps to something coarser, "Predictive Failure" in particular.
	physicalDrive.Reason = facts.status
	physicalDrive.ID = physicalDrive.Slot.String()

	return physicalDrive, nil
}

// parsePDLine parses a line of the physicaldrive command output
// and updates the PhysicalDrive entity.
// nolint: cyclop,gocognit // The switch statement is necessary
// to parse the different key-value pairs.
func (s *SSACLI) parsePDLine( //nolint:funlen // This function is long and not compressible
	physicalDrive *physicaldrive.PhysicalDrive,
	facts *ssacliDriveFacts,
	line string,
) error {
	key, value := utils.ParseLineDetail(line)

	// Parse the key-value pair
	switch key {
	case "Port", "Box", "Bay":
		parseSlotInfo(physicalDrive, key, value)

	case "Model":
		splitLine := strings.Fields(value)
		physicalDrive.Vendor = splitLine[0]
		physicalDrive.Model = splitLine[1]

	case "Serial Number":
		physicalDrive.Serial = value

	case "Size":
		size, err := utils.ConvertSizeBytes(value)
		if err != nil {
			return errors.Wrap(err, "failed to convert size to bytes")
		}

		physicalDrive.Size = size

	case "Status":
		// First one wins: a block repeats the key for other purposes further
		// down, e.g. "Drive Authentication Status".
		if facts.status == "" {
			facts.status = value
		}

	case "Drive Type":
		facts.driveType = value

	case "Interface Type":
		mapInterfaceType := map[string]physicaldrive.DiskType{
			"SATA":            physicaldrive.DiskTypeHDD,
			"SAS":             physicaldrive.DiskTypeHDD,
			"Solid State SAS": physicaldrive.DiskTypeSSD,
		}

		// A failed drive is printed "Interface Type: Unknown" (seen on a
		// P816i-a in Mixed mode), and a drive of another kind may be printed
		// with an interface not listed here: that must not fail the inventory
		// of the whole controller. The type is then left to "Rotational
		// Speed", or unknown.
		if interfaceType, ok := mapInterfaceType[value]; ok {
			physicalDrive.Type = interfaceType
		}

	case "Rotational Speed":
		// A failed drive still prints its rotational speed: a spinning drive
		// is an HDD, whatever its interface type says. Consumers keep HDDs
		// only, so a failed HDD of unknown type would vanish from them
		// instead of being reported failed.
		if rpm, err := strconv.Atoi(value); err == nil && rpm > 0 &&
			physicalDrive.Type == physicaldrive.DiskTypeUnknown {
			physicalDrive.Type = physicaldrive.DiskTypeHDD
		}

	case "Disk Name":
		physicalDrive.DevicePath = value

		// getBlockDevice only refines the status: a mounted or formatted device
		// is in use. A drive whose device node has disappeared (e.g. a failed or
		// pulled drive) makes the lsblk lookup fail; that must not abort
		// discovery for the whole controller. The usage of the device is then
		// unknown, which keeps a free drive from being offered (see pdStatus),
		// and its path is dropped: the kernel can reuse a vanished /dev/sdX
		// name for another disk. Any other failure, such as lsblk missing or
		// its output changing, is still an error: ignoring it would silently
		// blank every drive.
		blockDevice, err := s.getBlockDevice(value)
		if err != nil {
			if s.deviceNodeExists(value) {
				return errors.Wrapf(err, "failed to inspect block device %s", value)
			}

			facts.blockDeviceUnknown = true
			physicalDrive.DevicePath = ""

			break
		}

		facts.blockDeviceUsed = isBlockDeviceUsed(blockDevice)
		// TODO miss permanent path
	}

	return nil
}

func (s *SSACLI) deviceNodeExists(devicePath string) bool {
	if s.deviceExists != nil {
		return s.deviceExists(devicePath)
	}

	return utils.FileExists(devicePath)
}

func (s *SSACLI) getBlockDevice(devicePath string) (*BlockDevice, error) {
	output, err := s.LSBLK.Run([]string{
		devicePath,
		lsblkPathsFlag,
		lsblkBytesFlag,
		"--nodeps",
		lsblkJSONFlag,
		lsblkOutputFlag,
		lsblkColumns,
	})
	if err != nil {
		return nil, errors.Wrap(err, "failed to get block device using lsblk")
	}

	blockDevices, err := ParseLSBLKOutput(output)
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse lsblk command output")
	}

	if len(blockDevices) <= 0 {
		return nil, errors.Errorf("block device not found: %s", devicePath)
	}

	return &blockDevices[0], nil
}

// parseSlotInfo parses the slot information and updates the PhysicalDrive entity.
func parseSlotInfo(pd *physicaldrive.PhysicalDrive, key, value string) {
	switch key {
	case "Port":
		pd.Slot.Port = value
	case "Box":
		pd.Slot.Enclosure = value
	case "Bay":
		pd.Slot.Bay = value
	}
}

// isBlockDeviceUsed checks if a block device is used.
// If the device is mounted or has a filesystem type, it is considered used.
// Otherwise, it is considered unassigned good.
func isBlockDeviceUsed(device *BlockDevice) bool {
	if device.MountPoint != "" || device.FileSystemType != "" || device.PartitionType != "" {
		return true
	}

	return false
}

// parseSSACLIStatus maps an ssacli "Status:" value to a PDStatus. Unknown
// values are mapped to PDStatusUnknown rather than aborting the whole inventory
// call; callers can read PhysicalDrive.Reason to recover the raw label.
func parseSSACLIStatus(value string) physicaldrive.PDStatus {
	if status, ok := ssacliStatusMap[value]; ok {
		return status
	}

	return physicaldrive.PDStatusUnknown
}
