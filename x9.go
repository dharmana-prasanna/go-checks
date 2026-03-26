package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/moov-io/imagecashletter"
)

// CheckMetadata holds the banking metadata for creating an X9.37 from scratch.
type CheckMetadata struct {
	Routing string
	Account string
	Amount  int
}

// CheckFields is the JSON config used by generate and clone commands.
type CheckFields struct {
	Routing     string   `json:"routing"`
	Account     string   `json:"account"`
	Amount      int      `json:"amount"`
	CheckNumber string   `json:"checkNumber"`
	Name        string   `json:"name"`
	Address     []string `json:"address"`
	BankName    string   `json:"bankName"`
	BankAddress []string `json:"bankAddress"`
	PayTo       string   `json:"payTo"`
	AmountWords string   `json:"amountWords"`
	Date        string   `json:"date"`
	Memo        string   `json:"memo"`
}

// CreateX9 embeds two TIFF check images (front and back) into a valid X9.37 (ICL) file.
// The file is written with EBCDIC encoding and 4-byte variable-length record prefixes.
func CreateX9(frontPath, backPath string, meta CheckMetadata, outputPath string) error {
	if len(meta.Routing) != 9 {
		return fmt.Errorf("routing number must be exactly 9 digits, got %d", len(meta.Routing))
	}

	frontData, err := os.ReadFile(frontPath)
	if err != nil {
		return fmt.Errorf("read front image: %w", err)
	}
	backData, err := os.ReadFile(backPath)
	if err != nil {
		return fmt.Errorf("read back image: %w", err)
	}

	return createX9FromData(frontData, backData, meta, outputPath)
}

func createX9FromData(frontData, backData []byte, meta CheckMetadata, outputPath string) error {

	now := time.Now()
	routing := meta.Routing
	payorRouting := routing[:8]
	checkDigit := string(routing[8])

	fh := imagecashletter.NewFileHeader()
	fh.StandardLevel = "03"
	fh.TestFileIndicator = "T"
	fh.ImmediateDestination = routing
	fh.ImmediateOrigin = routing
	fh.FileCreationDate = now
	fh.FileCreationTime = now
	fh.ResendIndicator = "N"
	fh.ImmediateDestinationName = "DEST BANK"
	fh.ImmediateOriginName = "ORIGIN BANK"
	fh.FileIDModifier = "1"

	clh := imagecashletter.NewCashLetterHeader()
	clh.CollectionTypeIndicator = "01"
	clh.DestinationRoutingNumber = routing
	clh.ECEInstitutionRoutingNumber = routing
	clh.CashLetterBusinessDate = now
	clh.CashLetterCreationDate = now
	clh.CashLetterCreationTime = now
	clh.RecordTypeIndicator = "I"
	clh.DocumentationTypeIndicator = "G"
	clh.CashLetterID = "A1"
	clh.FedWorkType = "C"

	bh := imagecashletter.NewBundleHeader()
	bh.CollectionTypeIndicator = "01"
	bh.DestinationRoutingNumber = routing
	bh.ECEInstitutionRoutingNumber = routing
	bh.BundleBusinessDate = now
	bh.BundleCreationDate = now
	bh.BundleID = "1"
	bh.BundleSequenceNumber = "1"

	cd := imagecashletter.NewCheckDetail()
	cd.PayorBankRoutingNumber = payorRouting
	cd.PayorBankCheckDigit = checkDigit
	cd.OnUs = meta.Account
	cd.ItemAmount = meta.Amount
	cd.EceInstitutionItemSequenceNumber = "1"
	cd.DocumentationTypeIndicator = "G"
	cd.BOFDIndicator = "Y"
	cd.AddendumCount = 0
	cd.CorrectionIndicator = 0
	cd.ArchiveTypeIndicator = "B"

	frontLen := fmt.Sprintf("%d", len(frontData))
	backLen := fmt.Sprintf("%d", len(backData))

	ivdFront := imagecashletter.NewImageViewDetail()
	ivdFront.ImageIndicator = 1
	ivdFront.ImageCreatorRoutingNumber = routing
	ivdFront.ImageCreatorDate = now
	ivdFront.ImageViewFormatIndicator = "00"
	ivdFront.ImageViewCompressionAlgorithm = "00"
	ivdFront.ImageViewDataSize = frontLen
	ivdFront.ViewSideIndicator = 0
	ivdFront.ViewDescriptor = "00"
	ivdFront.DigitalSignatureIndicator = 0

	ivDataFront := imagecashletter.NewImageViewData()
	ivDataFront.EceInstitutionRoutingNumber = routing
	ivDataFront.BundleBusinessDate = now
	ivDataFront.CycleNumber = "1"
	ivDataFront.EceInstitutionItemSequenceNumber = "1"
	ivDataFront.LengthImageData = frontLen
	ivDataFront.ImageData = frontData

	ivdBack := imagecashletter.NewImageViewDetail()
	ivdBack.ImageIndicator = 1
	ivdBack.ImageCreatorRoutingNumber = routing
	ivdBack.ImageCreatorDate = now
	ivdBack.ImageViewFormatIndicator = "00"
	ivdBack.ImageViewCompressionAlgorithm = "00"
	ivdBack.ImageViewDataSize = backLen
	ivdBack.ViewSideIndicator = 1
	ivdBack.ViewDescriptor = "00"
	ivdBack.DigitalSignatureIndicator = 0

	ivDataBack := imagecashletter.NewImageViewData()
	ivDataBack.EceInstitutionRoutingNumber = routing
	ivDataBack.BundleBusinessDate = now
	ivDataBack.CycleNumber = "1"
	ivDataBack.EceInstitutionItemSequenceNumber = "1"
	ivDataBack.LengthImageData = backLen
	ivDataBack.ImageData = backData

	cd.AddImageViewDetail(ivdFront)
	cd.AddImageViewData(ivDataFront)
	cd.AddImageViewDetail(ivdBack)
	cd.AddImageViewData(ivDataBack)

	bundle := imagecashletter.NewBundle(bh)
	bundle.AddCheckDetail(cd)

	cashLetter := imagecashletter.NewCashLetter(clh)
	cashLetter.AddBundle(bundle)
	if err := cashLetter.Create(); err != nil {
		return fmt.Errorf("create cash letter: %w", err)
	}

	file := imagecashletter.NewFile()
	file.SetHeader(fh)
	file.AddCashLetter(cashLetter)
	if err := file.Create(); err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	if err := file.Validate(); err != nil {
		return fmt.Errorf("validate file: %w", err)
	}

	return writeX9(file, outputPath)
}

// CloneX9 parses an existing X9.37 file, overwrites the record-level metadata
// (routing, account, amount) with values from fields, regenerates the control
// records, and writes a new X9.37 file. The embedded images are preserved as-is.
func CloneX9(sourcePath string, fields CheckFields, outputPath string) error {
	f, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer f.Close()

	r := imagecashletter.NewReader(f,
		imagecashletter.ReadVariableLineLengthOption(),
		imagecashletter.ReadEbcdicEncodingOption(),
		imagecashletter.BufferSizeOption(10*1024*1024),
	)

	file, err := r.Read()
	if err != nil {
		return fmt.Errorf("parse source: %w", err)
	}

	routing := fields.Routing
	if routing != "" {
		if len(routing) != 9 {
			return fmt.Errorf("routing must be exactly 9 digits, got %d", len(routing))
		}
		payorRouting := routing[:8]
		checkDigit := string(routing[8])

		file.Header.ImmediateDestination = routing
		file.Header.ImmediateOrigin = routing

		for _, cl := range file.CashLetters {
			cl.CashLetterHeader.DestinationRoutingNumber = routing
			cl.CashLetterHeader.ECEInstitutionRoutingNumber = routing

			for _, bundle := range cl.Bundles {
				bundle.BundleHeader.DestinationRoutingNumber = routing
				bundle.BundleHeader.ECEInstitutionRoutingNumber = routing

				for _, check := range bundle.Checks {
					check.PayorBankRoutingNumber = payorRouting
					check.PayorBankCheckDigit = checkDigit

					for _, ivd := range check.ImageViewDetail {
						ivd.ImageCreatorRoutingNumber = routing
					}
					for _, ivData := range check.ImageViewData {
						ivData.EceInstitutionRoutingNumber = routing
					}
				}
			}
		}
	}

	if fields.Account != "" {
		for _, cl := range file.CashLetters {
			for _, bundle := range cl.Bundles {
				for _, check := range bundle.Checks {
					check.OnUs = fields.Account
				}
			}
		}
	}

	if fields.Amount > 0 {
		for _, cl := range file.CashLetters {
			for _, bundle := range cl.Bundles {
				for _, check := range bundle.Checks {
					check.ItemAmount = fields.Amount
				}
			}
		}
	}

	if fields.CheckNumber != "" {
		for _, cl := range file.CashLetters {
			for _, bundle := range cl.Bundles {
				for _, check := range bundle.Checks {
					check.EceInstitutionItemSequenceNumber = fields.CheckNumber
				}
			}
		}
	}

	// Regenerate control records (70, 90, 99) to reflect updated values
	if err := file.Create(); err != nil {
		return fmt.Errorf("recreate file: %w", err)
	}
	if err := file.Validate(); err != nil {
		return fmt.Errorf("validate file: %w", err)
	}

	return writeX9(&file, outputPath)
}

// ExtractX9 parses an X9.37 file (EBCDIC with variable-length records), extracts the
// TIFF image data from Record 52, and saves as recovered_front.tif / recovered_back.tif.
func ExtractX9(x9Path, outputDir string) error {
	f, err := os.Open(x9Path)
	if err != nil {
		return fmt.Errorf("open X9 file: %w", err)
	}
	defer f.Close()

	r := imagecashletter.NewReader(f,
		imagecashletter.ReadVariableLineLengthOption(),
		imagecashletter.ReadEbcdicEncodingOption(),
		imagecashletter.BufferSizeOption(10*1024*1024),
	)

	file, err := r.Read()
	if err != nil {
		return fmt.Errorf("parse X9 file: %w", err)
	}
	if err := file.Validate(); err != nil {
		return fmt.Errorf("validate X9 file: %w", err)
	}

	if len(file.CashLetters) == 0 {
		return fmt.Errorf("no cash letters in file")
	}
	cl := file.CashLetters[0]

	if len(cl.Bundles) == 0 {
		return fmt.Errorf("no bundles in cash letter")
	}
	bundle := cl.Bundles[0]

	if len(bundle.Checks) == 0 {
		return fmt.Errorf("no check details in bundle")
	}
	check := bundle.Checks[0]

	if len(check.ImageViewData) < 2 {
		return fmt.Errorf("expected at least 2 Image View Data records, found %d", len(check.ImageViewData))
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	names := []string{"recovered_front.tif", "recovered_back.tif"}
	for i := 0; i < 2; i++ {
		ivData := check.ImageViewData[i]
		imageData := ivData.ImageData

		if len(imageData) == 0 {
			decoded, decErr := ivData.DecodeImageData()
			if decErr == nil && len(decoded) > 0 {
				imageData = decoded
			}
		}
		if len(imageData) == 0 {
			return fmt.Errorf("Record 52 at index %d contains no image data", i)
		}

		outPath := filepath.Join(outputDir, names[i])
		if err := os.WriteFile(outPath, imageData, 0644); err != nil {
			return fmt.Errorf("write %s: %w", outPath, err)
		}
		fmt.Printf("Extracted: %s (%d bytes)\n", outPath, len(imageData))
	}

	return nil
}

// ValidateX9 parses an X9.37 file and runs structural + field validation,
// printing a detailed summary of the file contents.
func ValidateX9(x9Path string) error {
	f, err := os.Open(x9Path)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	r := imagecashletter.NewReader(f,
		imagecashletter.ReadVariableLineLengthOption(),
		imagecashletter.ReadEbcdicEncodingOption(),
		imagecashletter.BufferSizeOption(10*1024*1024),
	)

	file, err := r.Read()
	if err != nil {
		return fmt.Errorf("parse error: %w", err)
	}
	if err := file.Validate(); err != nil {
		return fmt.Errorf("validation error: %w", err)
	}

	// Print file header
	fmt.Println("VALID X9.37 file")
	fmt.Println("")
	fmt.Println("File Header (Record 01):")
	fmt.Printf("  Standard Level:          %s\n", file.Header.StandardLevel)
	fmt.Printf("  Immediate Destination:   %s\n", file.Header.ImmediateDestination)
	fmt.Printf("  Immediate Origin:        %s\n", file.Header.ImmediateOrigin)
	fmt.Printf("  Creation Date:           %s\n", file.Header.FileCreationDate)
	fmt.Printf("  Creation Time:           %s\n", file.Header.FileCreationTime)
	fmt.Printf("  Destination Name:        %s\n", file.Header.ImmediateDestinationName)
	fmt.Printf("  Origin Name:             %s\n", file.Header.ImmediateOriginName)

	fmt.Printf("\nCash Letters: %d\n", len(file.CashLetters))
	for cli, cl := range file.CashLetters {
		fmt.Printf("\n  Cash Letter %d (Record 10):\n", cli+1)
		fmt.Printf("    Destination Routing:  %s\n", cl.CashLetterHeader.DestinationRoutingNumber)
		fmt.Printf("    ECE Institution:      %s\n", cl.CashLetterHeader.ECEInstitutionRoutingNumber)
		fmt.Printf("    Bundles: %d\n", len(cl.Bundles))

		for bi, bundle := range cl.Bundles {
			fmt.Printf("\n    Bundle %d (Record 20):\n", bi+1)
			fmt.Printf("      Checks: %d\n", len(bundle.Checks))

			for ci, check := range bundle.Checks {
				fmt.Printf("\n      Check %d (Record 25):\n", ci+1)
				fmt.Printf("        Payor Routing:     %s\n", check.PayorBankRoutingNumber)
				fmt.Printf("        On-Us (Account):   %s\n", check.OnUs)
				fmt.Printf("        Amount:            $%.2f\n", float64(check.ItemAmount)/100)
				fmt.Printf("        Sequence Number:   %s\n", check.EceInstitutionItemSequenceNumber)
				fmt.Printf("        Image Views:       %d detail, %d data\n",
					len(check.ImageViewDetail), len(check.ImageViewData))

				for ivi, ivd := range check.ImageViewData {
					imgLen := len(ivd.ImageData)
					if imgLen == 0 {
						if decoded, decErr := ivd.DecodeImageData(); decErr == nil {
							imgLen = len(decoded)
						}
					}
					side := "front"
					if ivi == 1 {
						side = "back"
					}
					fmt.Printf("        Image %d (%s):      %d bytes\n", ivi+1, side, imgLen)
				}
			}
		}
	}

	fmt.Println("\nAll records passed validation.")
	return nil
}

func writeX9(file *imagecashletter.File, outputPath string) error {
	fd, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer fd.Close()

	w := imagecashletter.NewWriter(fd,
		imagecashletter.WriteVariableLineLengthOption(),
		imagecashletter.WriteEbcdicEncodingOption(),
	)
	if err := w.Write(file); err != nil {
		return fmt.Errorf("write X9.37: %w", err)
	}
	w.Flush()
	return nil
}
