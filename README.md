# go-checks — X9.37 Image Cash Letter Utility

Creates, generates, and parses X9.37 (ICL) files for Check 21 processing using the
[moov-io/imagecashletter](https://github.com/moov-io/imagecashletter) library.

## Prerequisites (one-time setup)

### Step 1: Install Go

Open **Terminal** (search for "Terminal" in Spotlight or find it in Applications > Utilities).

**Option A — Using Homebrew (recommended):**

If you already have Homebrew installed:

```bash
brew install go
```

If you don't have Homebrew, install it first:

```bash
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
brew install go
```

**Option B — Manual download:**

1. Go to https://go.dev/dl/
2. Download the **macOS ARM64** installer (`.pkg` file) — for Apple Silicon Macs (M1/M2/M3/M4)
   - If you have an older Intel Mac, download the **macOS AMD64** version instead
3. Double-click the `.pkg` file and follow the installer
4. Close and reopen Terminal

**Verify Go is installed:**

```bash
go version
```

You should see something like `go version go1.24.1 darwin/arm64`.

### Step 2: Download this project

If you received this project as a ZIP file, unzip it. If using git:

```bash
git clone <repo-url>
cd go-checks
```

### Step 3: Download dependencies

Inside the `go-checks` folder, run:

```bash
go mod tidy
```

This downloads all required libraries automatically.

### Step 4: Build the tool

```bash
go build -o go-checks .
```

This creates an executable file called `go-checks` in the current folder.

---

## Quick Start

### Generate a check image and X9.37 file

1. Edit `check_config.json` with your check details (or use the sample provided):

```json
{
  "routing": "031111649",
  "account": "7111921662",
  "amount": 300000,
  "checkNumber": "193",
  "name": "BOB TEST",
  "address": ["773 STACY DR., APT. 2B", "WHEELING, IL 60090"],
  "bankName": "CAPTECH Bank",
  "bankAddress": ["630 EAST MARKET STREET", "GREENWOOD, DE 19950"],
  "payTo": "JOHN DOE",
  "amountWords": "Three thousand dollars only",
  "date": "03/26/2026",
  "memo": "Test purpose"
}
```

**Field reference:**

| Field | Description | Example |
|-------|-------------|---------|
| `routing` | 9-digit bank routing number | `"031111649"` |
| `account` | Account number | `"7111921662"` |
| `amount` | Amount in **cents** (e.g. $3,000.00 = 300000) | `300000` |
| `checkNumber` | Check number | `"193"` |
| `name` | Account holder name (top-left of check) | `"BOB TEST"` |
| `address` | Address lines (array) | `["123 MAIN ST", "CITY, ST 12345"]` |
| `bankName` | Bank name | `"CAPTECH Bank"` |
| `bankAddress` | Bank address lines (array) | `["630 EAST MARKET ST", "GREENWOOD, DE 19950"]` |
| `payTo` | Pay to the order of | `"JOHN DOE"` |
| `amountWords` | Written amount | `"Three thousand dollars only"` |
| `date` | Check date (MM/DD/YYYY), defaults to today | `"03/26/2026"` |
| `memo` | Memo line | `"Test purpose"` |

2. Generate the X9.37 file:

```bash
./go-checks generate check_config.json output.x937
```

3. Extract check images from the X9.37 to view them:

```bash
./go-checks extract output.x937 ./recovered
```

This creates `recovered/recovered_front.tif` and `recovered/recovered_back.tif`.

4. Validate an X9.37 file:

```bash
./go-checks validate output.x937
```

---

## REST API (Swagger UI)

Start the web server:

```bash
./go-checks serve :8080
```

Then open **http://localhost:8080/** in your browser. You'll see an interactive Swagger UI where you can try all endpoints directly:

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/generate/front` | POST | Returns front check image (PNG) |
| `/api/generate/back` | POST | Returns back endorsement image (PNG) |
| `/api/generate/images` | POST | Returns both images in a ZIP |
| `/api/generate/x937` | POST | Returns X9.37 file |
| `/api/validate` | POST | Validates an uploaded X9.37 file |

To stop the server, press `Ctrl+C` in the terminal.

**Example with curl:**

```bash
# Generate front check image
curl -X POST http://localhost:8080/api/generate/front \
  -H "Content-Type: application/json" \
  -d @check_config.json -o check_front.png

# Generate X9.37 file
curl -X POST http://localhost:8080/api/generate/x937 \
  -H "Content-Type: application/json" \
  -d @check_config.json -o check.x937

# Validate an X9.37 file
curl -X POST http://localhost:8080/api/validate -F "file=@check.x937"
```

---

## All CLI Commands

```
go-checks — X9.37 Image Cash Letter utility

Commands:
  generate <config.json> [output.x937]
           Generate check images from scratch and wrap in X9.37

  create   <front.tiff> <back.tiff> <routing> <account> <amount_cents> [output.x937]
           Embed existing TIFF images into X9.37

  clone    <source.x937> <config.json> [output.x937]
           Copy X9.37, overriding routing/account/amount metadata

  extract  <file.x937> [output_dir]
           Parse X9.37 and recover front/back TIFF images

  validate <file.x937>
           Parse and validate X9.37 structure and field integrity

  serve    [addr]
           Start REST API server with Swagger UI (default :8080)
```

---

## Project Structure

| File | Purpose |
|------|---------|
| `generate.go` | Check image generator (front + back) |
| `x9.go` | CreateX9, CloneX9, ExtractX9, ValidateX9, GenerateX9 |
| `server.go` | REST API server with Swagger UI |
| `main.go` | CLI entry point |
| `check_config.json` | Sample config for generate command |
| `go.mod` / `go.sum` | Go dependency management |

---

## Troubleshooting

**"command not found: go"**
Go is not installed. Follow Step 1 above.

**"go: command not found" after installing**
Close and reopen Terminal, or run `source ~/.zshrc`.

**"./go-checks: no such file or directory"**
You need to build first: `go build -o go-checks .`

**"permission denied" when running ./go-checks**
Run: `chmod +x go-checks`

**"address already in use" when starting the server**
Another process is using port 8080. Either stop it or use a different port:
```bash
./go-checks serve :9090
```
