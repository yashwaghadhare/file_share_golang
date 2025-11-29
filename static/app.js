document.addEventListener("DOMContentLoaded", () => {
    initThemeToggle();

    const uploadForm = document.getElementById("uploadForm");
    if (uploadForm) {
        initUploadForm();
    }
});

window.addEventListener("load", () => {
    const overlay = document.getElementById("loadingOverlay");
    if (overlay) overlay.classList.add("hidden");
});

function initThemeToggle() {
    const toggle = document.getElementById("themeToggle");
    if (!toggle) return;

    const saved = localStorage.getItem("theme") || "dark";
    applyTheme(saved);

    toggle.addEventListener("click", () => {
        const now = document.body.classList.contains("theme-light") ? "dark" : "light";
        applyTheme(now);
        localStorage.setItem("theme", now);
    });
}

function applyTheme(theme) {
    document.body.classList.remove("theme-light", "theme-dark");
    if (theme === "light") {
        document.body.classList.add("theme-light");
        document.getElementById("themeToggle").textContent = "🌙";
    } else {
        document.body.classList.add("theme-dark");
        document.getElementById("themeToggle").textContent = "☀️";
    }
}

function initUploadForm() {
    const form = document.getElementById("uploadForm");
    const fileInput = document.getElementById("files");
    const dropzone = document.getElementById("dropzone");
    const dropzoneText = document.getElementById("dropzoneText");
    const overlay = document.getElementById("loadingOverlay");
    const progressBar = document.getElementById("progressBar");
    const progressText = document.getElementById("progressText");
    const progressContainer = document.getElementById("progressContainer");

    dropzone.addEventListener("click", () => fileInput.click());

    ["dragenter", "dragover"].forEach(evt => {
        dropzone.addEventListener(evt, e => {
            e.preventDefault();
            dropzone.classList.add("dragover");
        });
    });

    ["dragleave", "drop"].forEach(evt => {
        dropzone.addEventListener(evt, e => {
            e.preventDefault();
            dropzone.classList.remove("dragover");
        });
    });

    dropzone.addEventListener("drop", e => {
        const files = e.dataTransfer.files;
        fileInput.files = files;
        updateLabel(files);
    });

    fileInput.addEventListener("change", () => updateLabel(fileInput.files));

    function updateLabel(files) {
        if (!files || files.length === 0) {
            dropzoneText.textContent = "Drag & drop files here, or click to browse";
        } else if (files.length === 1) {
            dropzoneText.textContent = "Selected: " + files[0].name;
        } else {
            dropzoneText.textContent = files.length + " files selected";
        }
    }

    form.addEventListener("submit", e => {
        e.preventDefault();

        if (!fileInput.files.length) {
            alert("Select at least one file.");
            return;
        }

        const pass = document.getElementById("password").value.trim();
        if (!pass) {
            alert("Password required.");
            return;
        }

        const formData = new FormData(form);

        progressBar.style.width = "0%";
        progressText.textContent = "0%";
        progressContainer.classList.remove("hidden");
        overlay.classList.remove("hidden");

        const xhr = new XMLHttpRequest();
        xhr.open("POST", "/upload", true);

        xhr.upload.addEventListener("progress", e2 => {
            if (e2.lengthComputable) {
                const percent = Math.round((e2.loaded / e2.total) * 100);
                progressBar.style.width = percent + "%";
                progressText.textContent = percent + "%";
            }
        });

        xhr.onload = () => {
            overlay.classList.add("hidden");
            if (xhr.status >= 200 && xhr.status < 300) {
                document.open();
                document.write(xhr.responseText);
                document.close();
            } else {
                alert("Upload failed.");
            }
        };

        xhr.send(formData);
    });
}
