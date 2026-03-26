package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "generate":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: go-checks generate <config.json> [output.x937]")
			os.Exit(1)
		}
		configPath := os.Args[2]
		data, err := os.ReadFile(configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read config: %v\n", err)
			os.Exit(1)
		}
		var fields CheckFields
		if err := json.Unmarshal(data, &fields); err != nil {
			fmt.Fprintf(os.Stderr, "parse config: %v\n", err)
			os.Exit(1)
		}

		outputPath := "output.x937"
		if len(os.Args) > 3 {
			outputPath = os.Args[3]
		}

		fmt.Println("Generating check images and X9.37 file...")
		fmt.Printf("  Name:     %s\n", fields.Name)
		fmt.Printf("  Pay To:   %s\n", fields.PayTo)
		fmt.Printf("  Amount:   $%s\n", fmtDollars(fields.Amount))
		fmt.Printf("  Routing:  %s\n", fields.Routing)
		fmt.Printf("  Account:  %s\n", fields.Account)
		fmt.Printf("  Bank:     %s\n", fields.BankName)
		fmt.Printf("  Output:   %s\n", outputPath)

		if err := GenerateX9(fields, outputPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Done.")

	case "create":
		if len(os.Args) < 7 {
			fmt.Fprintln(os.Stderr, "Usage: go-checks create <front.tiff> <back.tiff> <routing> <account> <amount_cents> [output.x937]")
			os.Exit(1)
		}
		frontPath := os.Args[2]
		backPath := os.Args[3]
		routing := os.Args[4]
		account := os.Args[5]

		var amount int
		if _, err := fmt.Sscanf(os.Args[6], "%d", &amount); err != nil {
			fmt.Fprintf(os.Stderr, "invalid amount: %v\n", err)
			os.Exit(1)
		}

		meta := CheckMetadata{Routing: routing, Account: account, Amount: amount}

		outputPath := "output.x937"
		if len(os.Args) > 7 {
			outputPath = os.Args[7]
		}

		fmt.Printf("Creating X9.37 from TIFF files...\n")
		fmt.Printf("  Front: %s  Back: %s\n", frontPath, backPath)
		fmt.Printf("  Routing: %s  Account: %s  Amount: $%.2f\n", routing, account, float64(amount)/100)
		fmt.Printf("  Output: %s\n", outputPath)

		if err := CreateX9(frontPath, backPath, meta, outputPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Done.")

	case "clone":
		if len(os.Args) < 4 {
			fmt.Fprintln(os.Stderr, "Usage: go-checks clone <source.x937> <config.json> [output.x937]")
			os.Exit(1)
		}
		sourcePath := os.Args[2]
		configPath := os.Args[3]

		data, err := os.ReadFile(configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "read config: %v\n", err)
			os.Exit(1)
		}
		var fields CheckFields
		if err := json.Unmarshal(data, &fields); err != nil {
			fmt.Fprintf(os.Stderr, "parse config: %v\n", err)
			os.Exit(1)
		}

		outputPath := "output.x937"
		if len(os.Args) > 4 {
			outputPath = os.Args[4]
		}

		fmt.Printf("Cloning X9.37 with updated metadata...\n")
		fmt.Printf("  Source: %s  Output: %s\n", sourcePath, outputPath)
		if err := CloneX9(sourcePath, fields, outputPath); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Done.")

	case "extract":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: go-checks extract <file.x937> [output_dir]")
			os.Exit(1)
		}
		x9Path := os.Args[2]
		outputDir := "."
		if len(os.Args) > 3 {
			outputDir = os.Args[3]
		}

		fmt.Printf("Extracting images from %s...\n", x9Path)
		if err := ExtractX9(x9Path, outputDir); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Extraction complete.")

	case "validate":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: go-checks validate <file.x937>")
			os.Exit(1)
		}
		x9Path := os.Args[2]

		fmt.Printf("Validating %s...\n", x9Path)
		if err := ValidateX9(x9Path); err != nil {
			fmt.Fprintf(os.Stderr, "INVALID: %v\n", err)
			os.Exit(1)
		}

	case "serve":
		addr := ":8080"
		if len(os.Args) > 2 {
			addr = os.Args[2]
		}
		if err := StartServer(addr); err != nil {
			fmt.Fprintf(os.Stderr, "server error: %v\n", err)
			os.Exit(1)
		}

	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "go-checks — X9.37 Image Cash Letter utility")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Commands:")
	fmt.Fprintln(os.Stderr, "  generate <config.json> [output.x937]")
	fmt.Fprintln(os.Stderr, "          Generate check images from scratch and wrap in X9.37")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "  create  <front.tiff> <back.tiff> <routing> <account> <amount_cents> [output.x937]")
	fmt.Fprintln(os.Stderr, "          Embed existing TIFF images into X9.37")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "  clone   <source.x937> <config.json> [output.x937]")
	fmt.Fprintln(os.Stderr, "          Copy X9.37, overriding routing/account/amount metadata")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "  extract <file.x937> [output_dir]")
	fmt.Fprintln(os.Stderr, "          Parse X9.37 and recover front/back TIFF images")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "  validate <file.x937>")
	fmt.Fprintln(os.Stderr, "          Parse and validate X9.37 structure and field integrity")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "  serve   [addr]")
	fmt.Fprintln(os.Stderr, "          Start REST API server (default :8080)")
	fmt.Fprintln(os.Stderr, "          POST /api/generate/image  — JSON → PNG check image")
	fmt.Fprintln(os.Stderr, "          POST /api/generate/x937   — JSON → X9.37 file")
	fmt.Fprintln(os.Stderr, "          POST /api/validate        — upload X9.37 → validation result")
}
