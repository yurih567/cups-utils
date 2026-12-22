package transport

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winspool             = windows.NewLazySystemDLL("winspool.drv")
	procOpenPrinter      = winspool.NewProc("OpenPrinterW")
	procClosePrinter     = winspool.NewProc("ClosePrinter")
	procGetPrinterDriver = winspool.NewProc("GetPrinterDriverW")
	procStartDocPrinter  = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter    = winspool.NewProc("EndDocPrinter")
	procStartPagePrinter = winspool.NewProc("StartPagePrinter")
	procEndPagePrinter   = winspool.NewProc("EndPagePrinter")
	procWritePrinter     = winspool.NewProc("WritePrinter")
	procAbortPrinter     = winspool.NewProc("AbortPrinter")
)

// docInfo1 is DOC_INFO_1W.
type docInfo1 struct {
	docName    *uint16
	outputFile *uint16
	dataType   *uint16
}

// driverInfo8 is DRIVER_INFO_8W on 64-bit Windows, the only one the project is built for.
type driverInfo8 struct {
	version                 uint32
	name                    *uint16
	environment             *uint16
	driverPath              *uint16
	dataFile                *uint16
	configFile              *uint16
	helpFile                *uint16
	dependentFiles          *uint16
	monitorName             *uint16
	defaultDataType         *uint16
	previousNames           *uint16
	driverDate              windows.Filetime
	driverVersion           uint64
	mfgName                 *uint16
	oemURL                  *uint16
	hardwareID              *uint16
	provider                *uint16
	printProcessor          *uint16
	vendorSetup             *uint16
	colorProfiles           *uint16
	infPath                 *uint16
	printerDriverAttributes uint32
	coreDriverDependencies  *uint16
	minInboxDriverVerDate   windows.Filetime
	minInboxDriverVersion   uint64
}

// printerDriverXPS is PRINTER_DRIVER_XPS.
const printerDriverXPS = 0x2

type winspoolJob struct {
	printer windows.Handle
}

// openSpool opens a printer and starts a job on it. Nothing is printed if it fails.
func openSpool(name string) (spoolJob, error) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, fmt.Errorf("invalid printer name: %w", err)
	}
	if err := winspool.Load(); err != nil {
		return nil, err
	}

	var printer windows.Handle
	if err := call(procOpenPrinter, uintptr(unsafe.Pointer(namePtr)), uintptr(unsafe.Pointer(&printer)), 0); err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PRINTER_NAME) {
			return nil, fmt.Errorf("printer not found; use the name shown in Windows (Get-Printer lists them): %w", err)
		}
		return nil, fmt.Errorf("open printer: %w", err)
	}

	doc := docInfo1{
		docName:  windows.StringToUTF16Ptr("cups-print"),
		dataType: windows.StringToUTF16Ptr(rawDataType(printer)),
	}
	if err := call(procStartDocPrinter, uintptr(printer), 1, uintptr(unsafe.Pointer(&doc))); err != nil {
		_ = call(procClosePrinter, uintptr(printer))
		return nil, fmt.Errorf("start job: %w", err)
	}
	job := winspoolJob{printer: printer}
	if err := call(procStartPagePrinter, uintptr(printer)); err != nil {
		job.abort()
		return nil, fmt.Errorf("start page: %w", err)
	}
	return job, nil
}

// rawDataType is the data type that takes the bytes to the printer untouched. XPS-based drivers
// convert RAW, and need XPS_PASS. RAW is used when the driver cannot be read.
func rawDataType(printer windows.Handle) string {
	const raw = "RAW"
	var needed uint32
	_ = call(procGetPrinterDriver, uintptr(printer), 0, 8, 0, 0, uintptr(unsafe.Pointer(&needed)))
	if uintptr(needed) < unsafe.Sizeof(driverInfo8{}) {
		return raw
	}
	// uint64 keeps the buffer aligned for the structure.
	buf := make([]uint64, (needed+7)/8)
	err := call(procGetPrinterDriver, uintptr(printer), 0, 8, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed), uintptr(unsafe.Pointer(&needed)))
	if err != nil {
		return raw
	}
	if (*driverInfo8)(unsafe.Pointer(&buf[0])).printerDriverAttributes&printerDriverXPS != 0 {
		return "XPS_PASS"
	}
	return raw
}

func (j winspoolJob) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	var written uint32
	err := call(procWritePrinter, uintptr(j.printer), uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)), uintptr(unsafe.Pointer(&written)))
	return int(written), err
}

func (j winspoolJob) finish() error {
	err := call(procEndPagePrinter, uintptr(j.printer))
	if err == nil {
		err = call(procEndDocPrinter, uintptr(j.printer))
	}
	if err != nil {
		j.abort()
		return err
	}
	_ = call(procClosePrinter, uintptr(j.printer))
	return nil
}

// abort deletes the job from the queue, so that an incomplete receipt does not stay in it.
func (j winspoolJob) abort() {
	_ = call(procAbortPrinter, uintptr(j.printer))
	_ = call(procClosePrinter, uintptr(j.printer))
}

// call runs a spooler function, which returns 0 when it fails.
//
//go:uintptrescapes
func call(proc *windows.LazyProc, args ...uintptr) error {
	r, _, err := proc.Call(args...)
	if r != 0 {
		return nil
	}
	if errors.Is(err, windows.ERROR_SUCCESS) {
		return fmt.Errorf("%s failed", proc.Name)
	}
	return err
}
