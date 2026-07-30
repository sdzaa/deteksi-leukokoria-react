package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var apiBaseURL = func() string {
	if value := strings.TrimSpace(os.Getenv("API_BASE_URL")); value != "" {
		return value
	}
	return "http://127.0.0.1:8000"
}()

type App struct {
	ctx context.Context
	db  *sql.DB
}

type apiResponse struct {
	Code          int     `json:"code"`
	Status        string  `json:"status"`
	Confidence    float64 `json:"confidence"`
	ProcessTimeMs float64 `json:"process_time_ms"`
}

type apiErrorResponse struct {
	Detail string `json:"detail"`
}

type screeningRecord struct {
	Nama          string
	Umur          string
	Gender        string
	Whatsapp      string
	ImagePath     string
	Status        string
	Confidence    float64
	ProcessTimeMs float64
	CreatedAt     string
}

func NewApp() *App {
	app := &App{}
	if err := app.initDB(); err != nil {
		fmt.Printf("failed to initialize database: %v\n", err)
	}
	return app
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// CaptureUSBCamera mengambil satu frame langsung dari kamera USB melalui
func (a *App) CaptureUSBCamera() (string, error) {
	device := strings.TrimSpace(os.Getenv("CAMERA_DEVICE"))
	if device == "" {
		device = "/dev/video0"
	}

	parentCtx := a.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}

	captureCtx, cancel := context.WithTimeout(parentCtx, 15*time.Second)
	defer cancel()

	var imageBuffer bytes.Buffer
	var errorBuffer bytes.Buffer

	cmd := exec.CommandContext(
		captureCtx,
		"ffmpeg",
		"-hide_banner",
		"-loglevel", "error",
		"-f", "v4l2",
		"-video_size", "1280x720",
		"-i", device,
		"-frames:v", "1",
		"-an",
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"pipe:1",
	)
	cmd.Stdout = &imageBuffer
	cmd.Stderr = &errorBuffer

	if err := cmd.Run(); err != nil {
		if captureCtx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("kamera %s tidak merespons dalam 15 detik", device)
		}

		detail := strings.TrimSpace(errorBuffer.String())
		if detail == "" {
			detail = err.Error()
		}
		return "", fmt.Errorf("gagal mengambil foto dari %s: %s", device, detail)
	}

	if imageBuffer.Len() == 0 {
		return "", fmt.Errorf("kamera %s tidak menghasilkan gambar", device)
	}

	encoded := base64.StdEncoding.EncodeToString(imageBuffer.Bytes())
	return "data:image/jpeg;base64," + encoded, nil
}

func defaultDBPath() string {
	if value := strings.TrimSpace(os.Getenv("DB_PATH")); value != "" {
		return value
	}

	if home := strings.TrimSpace(os.Getenv("HOME")); home != "" {
		return filepath.Join(home, ".eye_screening", "eye_screening.db")
	}

	return filepath.Join(".", "eye_screening.db")
}

func (a *App) initDB() error {
	dbPath := defaultDBPath()
	dbDir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return fmt.Errorf("failed to create database directory %s: %w", dbDir, err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return fmt.Errorf("failed to open database %s: %w", dbPath, err)
	}

	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS screening_results (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		created_at TEXT NOT NULL,
		nama TEXT NOT NULL,
		umur TEXT NOT NULL,
		gender TEXT NOT NULL,
		whatsapp TEXT NOT NULL,
		image_path TEXT,
		status TEXT NOT NULL,
		confidence REAL NOT NULL,
		process_time_ms REAL NOT NULL
	)`)
	if err != nil {
		db.Close()
		return err
	}

	a.db = db
	return nil
}

func (a *App) saveScreening(record screeningRecord) error {
	if a.db == nil {
		return fmt.Errorf("database is not initialized")
	}

	_, err := a.db.Exec(`
		INSERT INTO screening_results (
			created_at, nama, umur, gender, whatsapp, image_path, status, confidence, process_time_ms
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, record.CreatedAt, record.Nama, record.Umur, record.Gender, record.Whatsapp, record.ImagePath, record.Status, record.Confidence, record.ProcessTimeMs)
	return err
}

func saveImageFromBase64(imageData string) (string, error) {
	if strings.TrimSpace(imageData) == "" {
		return "", fmt.Errorf("image data is empty")
	}

	prefix := "data:image/"
	mimeType := "image/png"
	content := imageData
	if strings.HasPrefix(imageData, prefix) {
		if idx := strings.Index(imageData, ","); idx >= 0 {
			meta := imageData[:idx]
			content = imageData[idx+1:]
			if strings.Contains(meta, ";base64") {
				mimeType = strings.TrimPrefix(meta, "data:")
				mimeType = strings.Split(mimeType, ";")[0]
			}
		}
	}

	decoded, err := base64.StdEncoding.DecodeString(content)
	if err != nil {
		return "", err
	}

	ext := ".png"
	switch mimeType {
	case "image/jpeg", "image/jpg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	}

	tempFile, err := os.CreateTemp("", "eye-*"+ext)
	if err != nil {
		return "", err
	}

	tempPath := tempFile.Name()
	if _, err := tempFile.Write(decoded); err != nil {
		tempFile.Close()
		os.Remove(tempPath)
		return "", err
	}
	if err := tempFile.Close(); err != nil {
		os.Remove(tempPath)
		return "", err
	}

	return tempPath, nil
}

// Fungsi ini WAJIB ada di app.go agar bisa dipanggil oleh React/TypeScript
func (a *App) callEyeCheckAPI(body []byte) (*apiResponse, error) {
	var apiResp apiResponse
	endpoint := strings.TrimRight(apiBaseURL, "/") + "/api/v1/eye_check"

	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")

		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(1 * time.Second)
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			var errResp apiErrorResponse
			if decodeErr := json.NewDecoder(resp.Body).Decode(&errResp); decodeErr == nil && strings.TrimSpace(errResp.Detail) != "" {
				return nil, fmt.Errorf("API returned status %s: %s", resp.Status, errResp.Detail)
			}
			bodyBytes, _ := io.ReadAll(resp.Body)
			return nil, fmt.Errorf("API returned status %s: %s", resp.Status, strings.TrimSpace(string(bodyBytes)))
		}

		if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
			lastErr = err
			time.Sleep(1 * time.Second)
			continue
		}
		return &apiResp, nil
	}

	return nil, lastErr
}

func (a *App) CekGejala(nama string, umur string, gender string, whatsapp string, imageData string) string {
	if strings.TrimSpace(imageData) == "" {
		return "Silakan ambil foto terlebih dahulu."
	}

	if a.db == nil {
		if err := a.initDB(); err != nil {
			return fmt.Sprintf("Gagal menyiapkan database: %v", err)
		}
	}

	imagePath, err := saveImageFromBase64(imageData)
	if err != nil {
		return fmt.Sprintf("Gagal menyiapkan gambar: %v", err)
	}
	payload := map[string]string{"img": imageData}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Sprintf("Gagal menyiapkan payload: %v", err)
	}

	apiResp, err := a.callEyeCheckAPI(body)
	if err != nil {
		return fmt.Sprintf("Gagal memproses gambar: %v", err)
	}

	if apiResp.Code != 200 {
		return fmt.Sprintf("Prediksi gagal. Kode respons: %d", apiResp.Code)
	}

	record := screeningRecord{
		Nama:          strings.TrimSpace(nama),
		Umur:          strings.TrimSpace(umur),
		Gender:        strings.TrimSpace(gender),
		Whatsapp:      strings.TrimSpace(whatsapp),
		ImagePath:     imagePath,
		Status:        strings.TrimSpace(apiResp.Status),
		Confidence:    apiResp.Confidence,
		ProcessTimeMs: apiResp.ProcessTimeMs,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	if err := a.saveScreening(record); err != nil {
		return fmt.Sprintf("Prediksi berhasil, tetapi gagal menyimpan hasil ke database: %v", err)
	}

	return fmt.Sprintf("HASIL TES\n\nNama: %s\nUmur: %s\nGender: %s\nWhatsapp: +62%s\nStatus: %s\nConfidence: %.2f%%\nWaktu Proses: %.0f ms", record.Nama, record.Umur, record.Gender, record.Whatsapp, record.Status, record.Confidence, record.ProcessTimeMs)
}

// SendWhatsApp membuka URL wa.me via perintah OS agar Wails/desktop membuka browser/WhatsApp
func (a *App) SendWhatsApp(phone string, message string) string {
	if strings.TrimSpace(phone) == "" {
		return "Nomor WhatsApp kosong"
	}

	u := fmt.Sprintf("https://wa.me/62%s?text=%s", strings.TrimSpace(phone), url.QueryEscape(message))

	// Try multiple open methods on Windows for better compatibility
	var lastErr error
	if runtime.GOOS == "windows" {
		// 1) rundll32
		if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start(); err == nil {
			fmt.Printf("Opened URL via rundll32: %s\n", u)
			return "OK:" + u
		} else {
			lastErr = err
		}

		// 2) cmd /c start "" <url>
		if err := exec.Command("cmd", "/c", "start", "", u).Start(); err == nil {
			fmt.Printf("Opened URL via cmd start: %s\n", u)
			return "OK:" + u
		} else {
			lastErr = err
		}

		// 3) explorer
		if err := exec.Command("explorer", u).Start(); err == nil {
			fmt.Printf("Opened URL via explorer: %s\n", u)
			return "OK:" + u
		} else {
			lastErr = err
		}
	} else if runtime.GOOS == "darwin" {
		if err := exec.Command("open", u).Start(); err == nil {
			fmt.Printf("Opened URL via open: %s\n", u)
			return "OK:" + u
		} else {
			lastErr = err
		}
	} else {
		if err := exec.Command("xdg-open", u).Start(); err == nil {
			fmt.Printf("Opened URL via xdg-open: %s\n", u)
			return "OK:" + u
		} else {
			lastErr = err
		}
	}

	if lastErr != nil {
		return fmt.Sprintf("Gagal membuka WhatsApp: %v | url:%s", lastErr, u)
	}

	return "OK:" + u
}
