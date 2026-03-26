package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/moov-io/imagecashletter"
	"golang.org/x/image/tiff"
)

func StartServer(addr string) error {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", handleSwaggerUI)
	mux.HandleFunc("GET /openapi.json", handleOpenAPISpec)
	mux.HandleFunc("POST /api/generate/front", handleGenerateFront)
	mux.HandleFunc("POST /api/generate/back", handleGenerateBack)
	mux.HandleFunc("POST /api/generate/images", handleGenerateImages)
	mux.HandleFunc("POST /api/generate/x937", handleGenerateX937)
	mux.HandleFunc("POST /api/validate", handleValidate)

	handler := withCORS(mux)

	log.Printf("Server listening on %s", addr)
	log.Printf("  Swagger UI:  http://localhost%s/", addr)
	log.Printf("  POST /api/generate/front   — returns front check image (PNG)")
	log.Printf("  POST /api/generate/back    — returns back check image (PNG)")
	log.Printf("  POST /api/generate/images  — returns both images (ZIP)")
	log.Printf("  POST /api/generate/x937    — returns X9.37 file")
	log.Printf("  POST /api/validate         — validates uploaded X9.37 file")
	return http.ListenAndServe(addr, handler)
}

func handleGenerateFront(w http.ResponseWriter, r *http.Request) {
	var fields CheckFields
	if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	if len(fields.Routing) != 9 {
		http.Error(w, "routing must be exactly 9 digits", http.StatusBadRequest)
		return
	}

	tiffData, err := generateFrontCheck(fields)
	if err != nil {
		http.Error(w, fmt.Sprintf("generate front: %v", err), http.StatusInternalServerError)
		return
	}
	servePNG(w, tiffData, "check_front.png")
}

func handleGenerateBack(w http.ResponseWriter, r *http.Request) {
	tiffData, err := generateBackCheck()
	if err != nil {
		http.Error(w, fmt.Sprintf("generate back: %v", err), http.StatusInternalServerError)
		return
	}
	servePNG(w, tiffData, "check_back.png")
}

func handleGenerateImages(w http.ResponseWriter, r *http.Request) {
	var fields CheckFields
	if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}
	if len(fields.Routing) != 9 {
		http.Error(w, "routing must be exactly 9 digits", http.StatusBadRequest)
		return
	}

	frontTiff, err := generateFrontCheck(fields)
	if err != nil {
		http.Error(w, fmt.Sprintf("generate front: %v", err), http.StatusInternalServerError)
		return
	}
	backTiff, err := generateBackCheck()
	if err != nil {
		http.Error(w, fmt.Sprintf("generate back: %v", err), http.StatusInternalServerError)
		return
	}

	frontPNG, err := tiffToPNG(frontTiff)
	if err != nil {
		http.Error(w, fmt.Sprintf("encode front: %v", err), http.StatusInternalServerError)
		return
	}
	backPNG, err := tiffToPNG(backTiff)
	if err != nil {
		http.Error(w, fmt.Sprintf("encode back: %v", err), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"check_front.png", frontPNG},
		{"check_back.png", backPNG},
	} {
		fw, _ := zw.Create(entry.name)
		fw.Write(entry.data)
	}
	zw.Close()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="check_images.zip"`)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	w.Write(buf.Bytes())
}

func servePNG(w http.ResponseWriter, tiffData []byte, filename string) {
	img, err := tiff.Decode(bytes.NewReader(tiffData))
	if err != nil {
		http.Error(w, fmt.Sprintf("decode TIFF: %v", err), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	if err := png.Encode(w, img); err != nil {
		log.Printf("encode PNG: %v", err)
	}
}

func tiffToPNG(tiffData []byte) ([]byte, error) {
	img, err := tiff.Decode(bytes.NewReader(tiffData))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// POST /api/generate/x937
// Body: CheckFields JSON
// Response: X9.37 file download
func handleGenerateX937(w http.ResponseWriter, r *http.Request) {
	var fields CheckFields
	if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
		http.Error(w, fmt.Sprintf("invalid JSON: %v", err), http.StatusBadRequest)
		return
	}

	if len(fields.Routing) != 9 {
		http.Error(w, "routing must be exactly 9 digits", http.StatusBadRequest)
		return
	}

	frontData, err := generateFrontCheck(fields)
	if err != nil {
		http.Error(w, fmt.Sprintf("generate front: %v", err), http.StatusInternalServerError)
		return
	}
	backData, err := generateBackCheck()
	if err != nil {
		http.Error(w, fmt.Sprintf("generate back: %v", err), http.StatusInternalServerError)
		return
	}

	meta := CheckMetadata{
		Routing: fields.Routing,
		Account: fields.Account,
		Amount:  fields.Amount,
	}

	file, err := buildX9File(frontData, backData, meta)
	if err != nil {
		http.Error(w, fmt.Sprintf("build X9: %v", err), http.StatusInternalServerError)
		return
	}

	var buf bytes.Buffer
	wr := imagecashletter.NewWriter(&buf,
		imagecashletter.WriteVariableLineLengthOption(),
		imagecashletter.WriteEbcdicEncodingOption(),
	)
	if err := wr.Write(file); err != nil {
		http.Error(w, fmt.Sprintf("write X9: %v", err), http.StatusInternalServerError)
		return
	}
	wr.Flush()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="check.x937"`)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	w.Write(buf.Bytes())
}

// POST /api/validate
// Body: multipart/form-data with "file" field, or raw X9.37 binary
// Response: JSON validation result
func handleValidate(w http.ResponseWriter, r *http.Request) {
	var data []byte
	var err error

	ct := r.Header.Get("Content-Type")
	if len(ct) >= 9 && ct[:9] == "multipart" {
		file, _, fErr := r.FormFile("file")
		if fErr != nil {
			http.Error(w, fmt.Sprintf("missing 'file' field: %v", fErr), http.StatusBadRequest)
			return
		}
		defer file.Close()
		data, err = io.ReadAll(file)
	} else {
		data, err = io.ReadAll(r.Body)
	}
	if err != nil {
		http.Error(w, fmt.Sprintf("read body: %v", err), http.StatusBadRequest)
		return
	}

	tmpFile, err := os.CreateTemp("", "validate-*.x937")
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)
	tmpFile.Write(data)
	tmpFile.Close()

	f, _ := os.Open(tmpPath)
	defer f.Close()

	reader := imagecashletter.NewReader(f,
		imagecashletter.ReadVariableLineLengthOption(),
		imagecashletter.ReadEbcdicEncodingOption(),
		imagecashletter.BufferSizeOption(10*1024*1024),
	)

	file, parseErr := reader.Read()
	if parseErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"valid": false, "error": fmt.Sprintf("parse error: %v", parseErr),
		})
		return
	}
	if valErr := file.Validate(); valErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"valid": false, "error": fmt.Sprintf("validation error: %v", valErr),
		})
		return
	}

	checks := 0
	images := 0
	for _, cl := range file.CashLetters {
		for _, b := range cl.Bundles {
			checks += len(b.Checks)
			for _, c := range b.Checks {
				images += len(c.ImageViewData)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"valid":       true,
		"cashLetters": len(file.CashLetters),
		"checks":      checks,
		"images":      images,
		"routing":     file.Header.ImmediateDestination,
		"origin":      file.Header.ImmediateOrigin,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func handleSwaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, swaggerHTML)
}

func handleOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprint(w, openAPISpec)
}

const swaggerHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>go-checks API</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>
    body { margin: 0; background: #fafafa; }
    .topbar { display: none; }
  </style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    SwaggerUIBundle({
      url: "/openapi.json",
      dom_id: "#swagger-ui",
      deepLinking: true,
      presets: [SwaggerUIBundle.presets.apis, SwaggerUIBundle.SwaggerUIStandalonePreset],
      layout: "BaseLayout"
    });
  </script>
</body>
</html>`

var openAPISpec = `{
  "openapi": "3.0.3",
  "info": {
    "title": "go-checks API",
    "description": "Generate check images and X9.37 (ICL) files for Check 21 processing",
    "version": "1.0.0"
  },
  "paths": {
    "/api/generate/front": {
      "post": {
        "summary": "Generate front check image",
        "description": "Generates the front check image (PNG) with all check details",
        "operationId": "generateFront",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": { "$ref": "#/components/schemas/CheckFields" },
              "example": {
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
            }
          }
        },
        "responses": {
          "200": {
            "description": "Front check PNG image",
            "content": {
              "image/png": {
                "schema": { "type": "string", "format": "binary" }
              }
            }
          },
          "400": { "description": "Invalid input" }
        }
      }
    },
    "/api/generate/back": {
      "post": {
        "summary": "Generate back check image",
        "description": "Generates the back endorsement image (PNG)",
        "operationId": "generateBack",
        "responses": {
          "200": {
            "description": "Back endorsement PNG image",
            "content": {
              "image/png": {
                "schema": { "type": "string", "format": "binary" }
              }
            }
          }
        }
      }
    },
    "/api/generate/images": {
      "post": {
        "summary": "Generate both check images (ZIP)",
        "description": "Generates front and back check images, returns them as a ZIP archive containing check_front.png and check_back.png",
        "operationId": "generateImages",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": { "$ref": "#/components/schemas/CheckFields" },
              "example": {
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
            }
          }
        },
        "responses": {
          "200": {
            "description": "ZIP archive with check_front.png and check_back.png",
            "content": {
              "application/zip": {
                "schema": { "type": "string", "format": "binary" }
              }
            }
          },
          "400": { "description": "Invalid input" }
        }
      }
    },
    "/api/generate/x937": {
      "post": {
        "summary": "Generate X9.37 file",
        "description": "Generates front and back check images, wraps them in a valid X9.37 (ICL) file with EBCDIC encoding",
        "operationId": "generateX937",
        "requestBody": {
          "required": true,
          "content": {
            "application/json": {
              "schema": { "$ref": "#/components/schemas/CheckFields" },
              "example": {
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
            }
          }
        },
        "responses": {
          "200": {
            "description": "X9.37 file download",
            "content": {
              "application/octet-stream": {
                "schema": { "type": "string", "format": "binary" }
              }
            }
          },
          "400": {
            "description": "Invalid input",
            "content": {
              "text/plain": {
                "schema": { "type": "string" }
              }
            }
          }
        }
      }
    },
    "/api/validate": {
      "post": {
        "summary": "Validate X9.37 file",
        "description": "Uploads an X9.37 file and validates its structure and field integrity",
        "operationId": "validateX937",
        "requestBody": {
          "required": true,
          "content": {
            "multipart/form-data": {
              "schema": {
                "type": "object",
                "required": ["file"],
                "properties": {
                  "file": {
                    "type": "string",
                    "format": "binary",
                    "description": "X9.37 file to validate"
                  }
                }
              }
            }
          }
        },
        "responses": {
          "200": {
            "description": "Validation passed",
            "content": {
              "application/json": {
                "schema": { "$ref": "#/components/schemas/ValidationResult" }
              }
            }
          },
          "400": {
            "description": "Validation failed",
            "content": {
              "application/json": {
                "schema": { "$ref": "#/components/schemas/ValidationError" }
              }
            }
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "CheckFields": {
        "type": "object",
        "required": ["routing", "account", "amount", "checkNumber", "name"],
        "properties": {
          "routing":     { "type": "string",  "description": "9-digit routing number", "example": "031111649" },
          "account":     { "type": "string",  "description": "Account number", "example": "7111921662" },
          "amount":      { "type": "integer", "description": "Amount in cents", "example": 300000 },
          "checkNumber": { "type": "string",  "description": "Check number", "example": "193" },
          "name":        { "type": "string",  "description": "Account holder name", "example": "BOB TEST" },
          "address":     { "type": "array", "items": { "type": "string" }, "description": "Address lines", "example": ["773 STACY DR., APT. 2B", "WHEELING, IL 60090"] },
          "bankName":    { "type": "string",  "description": "Bank name", "example": "CAPTECH Bank" },
          "bankAddress": { "type": "array", "items": { "type": "string" }, "description": "Bank address lines", "example": ["630 EAST MARKET STREET", "GREENWOOD, DE 19950"] },
          "payTo":       { "type": "string",  "description": "Payee name", "example": "JOHN DOE" },
          "amountWords": { "type": "string",  "description": "Amount in words", "example": "Three thousand dollars only" },
          "date":        { "type": "string",  "description": "Check date (MM/DD/YYYY)", "example": "03/26/2026" },
          "memo":        { "type": "string",  "description": "Memo line", "example": "Test purpose" }
        }
      },
      "ValidationResult": {
        "type": "object",
        "properties": {
          "valid":       { "type": "boolean", "example": true },
          "cashLetters": { "type": "integer", "example": 1 },
          "checks":      { "type": "integer", "example": 1 },
          "images":      { "type": "integer", "example": 2 },
          "routing":     { "type": "string",  "example": "031111649" },
          "origin":      { "type": "string",  "example": "031111649" }
        }
      },
      "ValidationError": {
        "type": "object",
        "properties": {
          "valid": { "type": "boolean", "example": false },
          "error": { "type": "string",  "example": "parse error: ..." }
        }
      }
    }
  }
}`

// buildX9File assembles an imagecashletter.File in memory (no disk write).
func buildX9File(frontData, backData []byte, meta CheckMetadata) (*imagecashletter.File, error) {
	tmpDir, err := os.MkdirTemp("", "x9build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	tmpPath := filepath.Join(tmpDir, "out.x937")
	if err := createX9FromData(frontData, backData, meta, tmpPath); err != nil {
		return nil, err
	}

	f, err := os.Open(tmpPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	reader := imagecashletter.NewReader(f,
		imagecashletter.ReadVariableLineLengthOption(),
		imagecashletter.ReadEbcdicEncodingOption(),
		imagecashletter.BufferSizeOption(10*1024*1024),
	)
	file, err := reader.Read()
	if err != nil {
		return nil, err
	}
	return &file, nil
}
