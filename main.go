package main

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"
)

const (
	maxUploadSize = 100 << 20 // 100 MB
	linkTTL       = 24 * time.Hour
	keyLen        = 32
	saltSize      = 16
	nonceSize     = 12
	addr          = ":8080"
)

var tmpl *template.Template

// Block dangerous file types
var bannedExt = map[string]bool{
	".exe": true, ".bat": true, ".cmd": true, ".sh": true, ".msi": true,
	".com": true, ".scr": true, ".js": true, ".jar": true, ".vbs": true,
	".ps1": true, ".dll": true, ".so": true, ".dmg": true, ".apk": true,
}

// Metadata for a single file
type FileMeta struct {
	Name  string
	Size  int64
	Salt  []byte
	Nonce []byte
}

// Metadata for the upload
type StoredMeta struct {
	Files     []FileMeta
	ExpiresAt time.Time
}

func main() {

	os.MkdirAll("uploads", 0755)

	var err error
	tmpl, err = template.New("").
		Funcs(template.FuncMap{
			"getIcon":    getFileIcon,
			"formatSize": formatSize,
		}).
		ParseGlob("templates/*.html")

	if err != nil {
		log.Fatal("Template error:", err)
	}

	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	http.HandleFunc("/", uploadPageHandler)
	http.HandleFunc("/upload", uploadHandler)
	http.HandleFunc("/file/", fileHandler)

	go cleanupLoop()

	log.Println("Server running on", addr)
	http.ListenAndServe(addr, nil)
}

/////////////////////////////////////////////////////////////
// UPLOAD PAGE
/////////////////////////////////////////////////////////////

func uploadPageHandler(w http.ResponseWriter, r *http.Request) {
	renderTemplate(w, "upload.html", nil)
}

func uploadHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	r.ParseMultipartForm(maxUploadSize)

	password := strings.TrimSpace(r.FormValue("password"))
	if password == "" {
		http.Error(w, "Password required", 400)
		return
	}

	fileHeaders := r.MultipartForm.File["files"]
	if len(fileHeaders) == 0 {
		http.Error(w, "No files uploaded", 400)
		return
	}

	shareID := time.Now().Format("20060102_150405_") + randomID(4)
	shareDir := filepath.Join("uploads", shareID)
	os.MkdirAll(shareDir, 0755)

	var fileMetas []FileMeta

	for i, fh := range fileHeaders {

		if err := validateFile(fh); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}

		f, _ := fh.Open()
		raw, _ := io.ReadAll(f)
		f.Close()

		salt := randomBytes(saltSize)
		key, _ := deriveKey(password, salt)
		nonce := randomBytes(nonceSize)

		block, _ := aes.NewCipher(key)
		gcm, _ := cipher.NewGCM(block)

		encrypted := gcm.Seal(nil, nonce, raw, nil)
		encFilePath := filepath.Join(shareDir, fmt.Sprintf("%d.enc", i))
		os.WriteFile(encFilePath, encrypted, 0644)

		fileMetas = append(fileMetas, FileMeta{
			Name:  fh.Filename,
			Size:  int64(len(raw)),
			Salt:  salt,
			Nonce: nonce,
		})
	}

	meta := StoredMeta{
		Files:     fileMetas,
		ExpiresAt: time.Now().Add(linkTTL),
	}

	metaBytes, _ := json.Marshal(meta)
	os.WriteFile(filepath.Join(shareDir, "meta.json"), metaBytes, 0644)

	renderTemplate(w, "success.html", map[string]string{
		"URL": "/file/" + shareID,
	})
}

/////////////////////////////////////////////////////////////
// FILE DOWNLOAD + PASSWORD VALIDATION
/////////////////////////////////////////////////////////////

func fileHandler(w http.ResponseWriter, r *http.Request) {

	shareID := strings.TrimPrefix(r.URL.Path, "/file/")
	shareDir := filepath.Join("uploads", shareID)
	metaPath := filepath.Join(shareDir, "meta.json")

	metaBytes, err := os.ReadFile(metaPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var meta StoredMeta
	json.Unmarshal(metaBytes, &meta)

	if time.Now().After(meta.ExpiresAt) {
		os.RemoveAll(shareDir)
		http.NotFound(w, r)
		return
	}

	if r.Method == http.MethodGet {
		renderTemplate(w, "download.html", map[string]any{
			"ID":       shareID,
			"Files":    meta.Files,
			"ShowList": false,
		})
		return
	}

	r.ParseForm()
	password := r.FormValue("password")
	action := r.FormValue("action")

	switch action {

	case "list":
		//------------------------------------------------------
		// SECURITY CHECK → Try decrypting file 0 to validate
		//------------------------------------------------------
		if len(meta.Files) > 0 {
			f0 := meta.Files[0]
			encPath := filepath.Join(shareDir, "0.enc")

			ciphertext, _ := os.ReadFile(encPath)

			key, _ := deriveKey(password, f0.Salt)
			block, _ := aes.NewCipher(key)
			gcm, _ := cipher.NewGCM(block)

			_, decErr := gcm.Open(nil, f0.Nonce, ciphertext, nil)
			if decErr != nil {
				renderTemplate(w, "download.html", map[string]any{
					"ID":       shareID,
					"Error":    "Incorrect password",
					"ShowList": false,
				})
				return
			}
		}

		renderTemplate(w, "download.html", map[string]any{
			"ID":       shareID,
			"Files":    meta.Files,
			"ShowList": true,
			"Password": password,
		})
		return

	case "single":
		idx, _ := strconv.Atoi(r.FormValue("fileIndex"))
		fmeta := meta.Files[idx]

		encPath := filepath.Join(shareDir, fmt.Sprintf("%d.enc", idx))
		ciphertext, _ := os.ReadFile(encPath)

		key, _ := deriveKey(password, fmeta.Salt)
		block, _ := aes.NewCipher(key)
		gcm, _ := cipher.NewGCM(block)

		plain, err := gcm.Open(nil, fmeta.Nonce, ciphertext, nil)
		if err != nil {
			renderTemplate(w, "download.html", map[string]any{
				"ID":       shareID,
				"Files":    meta.Files,
				"ShowList": true,
				"Password": password,
				"Error":    "Incorrect password",
			})
			return
		}

		w.Header().Set("Content-Disposition",
			`attachment; filename="`+fmeta.Name+`"`)
		w.Write(plain)
		return

	case "zip":

		w.Header().Set("Content-Disposition",
			`attachment; filename="files.zip"`)
		w.Header().Set("Content-Type", "application/zip")

		zipWriter := zip.NewWriter(w)
		defer zipWriter.Close()

		for i, fmeta := range meta.Files {
			encPath := filepath.Join(shareDir, fmt.Sprintf("%d.enc", i))
			ciphertext, _ := os.ReadFile(encPath)

			key, _ := deriveKey(password, fmeta.Salt)
			block, _ := aes.NewCipher(key)
			gcm, _ := cipher.NewGCM(block)

			plain, err := gcm.Open(nil, fmeta.Nonce, ciphertext, nil)
			if err != nil {
				continue
			}

			zf, _ := zipWriter.Create(fmeta.Name)
			zf.Write(plain)
		}
		return
	}

	http.Error(w, "Invalid request", 400)
}

/////////////////////////////////////////////////////////////
// HELPERS
/////////////////////////////////////////////////////////////

func validateFile(h *multipart.FileHeader) error {
	ext := strings.ToLower(filepath.Ext(h.Filename))
	if bannedExt[ext] {
		return fmt.Errorf("Executable file types are blocked")
	}
	return nil
}

func deriveKey(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(password), salt, 1<<15, 8, 1, keyLen)
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func randomID(n int) string {
	return hex.EncodeToString(randomBytes(n))
}

func formatSize(size int64) string {
	const KB = 1024
	const MB = 1024 * KB

	if size >= MB {
		return fmt.Sprintf("%.2f MB", float64(size)/MB)
	}
	if size >= KB {
		return fmt.Sprintf("%d KB", size/KB)
	}
	return fmt.Sprintf("%d B", size)
}

func getFileIcon(name string) string {
	ext := strings.ToLower(filepath.Ext(name))

	switch ext {
	case ".pdf":
		return "/static/imgs/file_pdf.svg"
	case ".doc", ".docx":
		return "/static/imgs/file_doc.svg"
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return "/static/imgs/file_img.svg"
	case ".mp4", ".mkv", ".mov":
		return "/static/imgs/file_video.svg"
	case ".mp3", ".wav":
		return "/static/imgs/file_audio.svg"
	case ".zip", ".rar", ".7z":
		return "/static/imgs/file_zip.svg"
	case ".txt", ".md", ".json", ".csv":
		return "/static/imgs/file_text.svg"
	default:
		return "/static/imgs/file_other.svg"
	}
}

/////////////////////////////////////////////////////////////
// TEMPLATE RENDERER
/////////////////////////////////////////////////////////////

func renderTemplate(w http.ResponseWriter, name string, data any) {
	err := tmpl.ExecuteTemplate(w, name, data)
	if err != nil {
		http.Error(w, "Template error: "+err.Error(), 500)
	}
}

/////////////////////////////////////////////////////////////
// EXPIRY CLEANUP
/////////////////////////////////////////////////////////////

func cleanupLoop() {

	for {
		time.Sleep(5 * time.Minute)

		entries, _ := os.ReadDir("uploads")

		for _, e := range entries {
			shareDir := filepath.Join("uploads", e.Name())
			metaPath := filepath.Join(shareDir, "meta.json")

			metaBytes, err := os.ReadFile(metaPath)
			if err != nil {
				continue
			}

			var meta StoredMeta
			json.Unmarshal(metaBytes, &meta)

			if time.Now().After(meta.ExpiresAt) {
				os.RemoveAll(shareDir)
			}
		}
	}
}
