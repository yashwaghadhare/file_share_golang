# 🚀 Secure File Share (Go + HTML/CSS/JS)

A fully encrypted, password-protected, temporary file sharing system built with Golang, HTML, CSS, and JavaScript.  
**No user accounts required** — just upload, encrypt, get a secure link, and share. Files auto-expire after 24 hours.

---

## Features

- **End-to-End Encryption:**  
  AES-256-GCM encryption for every file, with password-derived keys (scrypt). Salt & nonce stored in metadata.

- **Multi-file Upload:**  
  Upload multiple files at once. Each file is encrypted and stored separately.

- **Password Protection:**  
  Files can only be decrypted with the correct password. Wrong password = no file list.

- **Shareable Links:**  
  Unique, random link for each upload. Valid for 24 hours, then auto-deleted.

- **Download as ZIP:**  
  Download all decrypted files as a ZIP archive.

- **Modern UI:**  
  Drag & drop upload, progress bars, QR code sharing, light/dark mode, file-type icons.

---

## Folder Structure

```
file_share_golang/
│
├── main.go
├── go.mod
├── go.sum
│
├── templates/
│   ├── upload.html
│   ├── success.html
│   └── download.html
│
├── static/
│   ├── style.css
│   ├── app.js
│   └── imgs/
│       ├── lock.svg
│       ├── eye.svg
│       ├── zip.svg
│       ├── file_pdf.svg
│       ├── file_doc.svg
│       ├── file_img.svg
│       ├── file_audio.svg
│       ├── file_video.svg
│       ├── file_zip.svg
│       └── file_other.svg
│
└── uploads/
    └── [auto-generated file directories]
```

---

## Installation & Setup

1. **Install dependencies**
    ```sh
    go mod tidy
    ```

2. **Run the server**
    ```sh
    go run main.go
    ```

3. **Open in your browser**
    ```
    http://localhost:8080
    ```

---

## How It Works

### Uploading

1. User selects files and enters a password.
2. Backend derives an encryption key using scrypt.
3. Each file is encrypted with AES-GCM.
4. Metadata (salt, nonce, original filename, file size) is saved in `meta.json`.
5. A unique link is generated:  
   `http://localhost:8080/file/{id}`

### Downloading

1. User opens the link and enters the password.
2. Backend validates password by decrypting the first file.
3. If correct, shows file list and download options (individual or ZIP).

---

## Security Notes

- **No file is stored unencrypted.**
- **Filenames are not encrypted** (optional upgrade available).
- **Wrong password reveals nothing** (not even filenames).
- **Executables are blocked** from upload.
- **Auto-cleanup:** Every 5 minutes, expired shares are deleted.