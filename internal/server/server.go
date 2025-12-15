package server

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"stego/internal/stego"
	"stego/internal/utils"
)

//go:embed web/*
var webFS embed.FS

type Config struct {
	ListenAddr string
	OutputDir  string
	MaxUpload  int64
}

type Server struct {
	cfg   Config
	store *fileStore
	stop  chan struct{}
	mux   *http.ServeMux
}

func New(cfg Config) *Server {
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8080"
	}
	if cfg.MaxUpload <= 0 {
		cfg.MaxUpload = 50 << 20 // 50MB
	}
	s := &Server{
		cfg:   cfg,
		store: newFileStore(15 * time.Minute),
		stop:  make(chan struct{}),
		mux:   http.NewServeMux(),
	}
	s.routes()
	go s.store.cleanupLoop(s.stop)
	return s
}

func (s *Server) Close() {
	close(s.stop)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.HandleFunc("/", s.handleIndex)
	s.mux.HandleFunc("/assets/", s.handleAssets)
	s.mux.HandleFunc("/api/embed", s.handleEmbed)
	s.mux.HandleFunc("/api/extract", s.handleExtract)
	s.mux.HandleFunc("/download/", s.handleDownload)
	s.mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "missing web assets", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request) {
	// /assets/style.css => web/style.css
	p := strings.TrimPrefix(r.URL.Path, "/assets/")
	if p == "" || strings.Contains(p, "..") {
		http.NotFound(w, r)
		return
	}
	file := path.Join("web", p)
	b, err := webFS.ReadFile(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ext := path.Ext(p)
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(b)
}

type jsonResp map[string]any

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, jsonResp{"ok": false, "error": msg})
}

func (s *Server) handleEmbed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUpload)

	if err := r.ParseMultipartForm(8 << 20); err != nil {
		badRequest(w, "Invalid form data (file too big?)")
		return
	}

	imgFile, imgHeader, err := r.FormFile("image")
	if err != nil {
		badRequest(w, "Please choose an image (.png or .jpg)")
		return
	}
	defer imgFile.Close()

	secret := r.FormValue("secret")
	password := r.FormValue("password")
	confirm := r.FormValue("confirm")
	outputName := r.FormValue("outputName")
	shuffled := r.FormValue("shuffled") != "0"

	if password == "" {
		badRequest(w, "Password is required.")
		return
	}
	if password != confirm {
		badRequest(w, "Passwords do not match.")
		return
	}
	if strings.TrimSpace(secret) == "" {
		badRequest(w, "Secret text is empty.")
		return
	}
	if len([]byte(secret)) > 100*1024 {
		badRequest(w, "Secret text too large (max 100 KB).")
		return
	}

	// Decode image
	img, imgType, err := stego.DecodeImage(imgFile)
	if err != nil {
		badRequest(w, "Failed to read image. Please use PNG or JPG/JPEG.")
		return
	}

	// Default output name
	if outputName == "" {
		base := strings.TrimSuffix(imgHeader.Filename, path.Ext(imgHeader.Filename))
		outputName = base + "_sealed.png"
	}
	outputName = utils.SanitizeFilename(outputName)

	outPNG, summary, err := stego.Embed(img, imgType, []byte(secret), password, shuffled)
	if err != nil {
		if errors.Is(err, stego.ErrEmpty) {
			badRequest(w, "Secret text is empty.")
			return
		}
		if errors.Is(err, stego.ErrTooLarge) {
			badRequest(w, fmt.Sprintf("Not enough capacity. Try a larger image or prefer PNG. Max secret for this image: %d bytes.", summary.MaxSecret))
			return
		}
		log.Printf("embed error: %v", err)
		writeJSON(w, http.StatusInternalServerError, jsonResp{"ok": false, "error": "Embedding failed."})
		return
	}

	id, err := utils.RandID(18)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, jsonResp{"ok": false, "error": "Internal error."})
		return
	}

	// Optional disk write
	serverPath, err := writeFile(s.cfg.OutputDir, id+"_"+outputName, outPNG)
	if err != nil {
		log.Printf("write file error: %v", err)
		serverPath = ""
	}

	s.store.put(id, fileEntry{
		Filename: outputName,
		Path:     serverPath,
		Data:     outPNG,
		Created:  time.Now(),
	})

	writeJSON(w, http.StatusOK, jsonResp{
		"ok":           true,
		"id":           id,
		"filename":     outputName,
		"download_url": "/download/" + id,
		"server_path":  serverPath,
		"summary":      summary,
	})
}

func (s *Server) handleExtract(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUpload)

	if err := r.ParseMultipartForm(8 << 20); err != nil {
		badRequest(w, "Invalid form data (file too big?)")
		return
	}

	imgFile, _, err := r.FormFile("image")
	if err != nil {
		badRequest(w, "Please choose an image.")
		return
	}
	defer imgFile.Close()

	password := r.FormValue("password")
	if password == "" {
		badRequest(w, "Password is required.")
		return
	}

	img, imgType, err := stego.DecodeImage(imgFile)
	if err != nil {
		badRequest(w, "Failed to read image. Please use PNG or JPG/JPEG.")
		return
	}

	plain, summary, err := stego.Extract(img, imgType, password)
	if err != nil {
		if errors.Is(err, utils.ErrNoPayload) {
			writeJSON(w, http.StatusNotFound, jsonResp{"ok": false, "error": "No embedded payload detected."})
			return
		}
		if errors.Is(err, utils.ErrAuthFailed) {
			writeJSON(w, http.StatusUnauthorized, jsonResp{"ok": false, "error": "Incorrect password or no payload found."})
			return
		}
		log.Printf("extract error: %v", err)
		writeJSON(w, http.StatusInternalServerError, jsonResp{"ok": false, "error": "Extraction failed."})
		return
	}

	writeJSON(w, http.StatusOK, jsonResp{
		"ok":      true,
		"secret":  string(plain),
		"summary": summary,
	})
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/download/") {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/download/")
	id = strings.TrimSpace(id)
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}

	e, ok := s.store.get(id)
	if !ok {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, e.Filename))
	w.Header().Set("Content-Length", strconv.Itoa(len(e.Data)))
	_, _ = w.Write(e.Data)

	s.store.delete(id)
}

func (s *Server) Run() error {
	log.Printf("SteGo HTTP listening on http://%s", s.cfg.ListenAddr)
	return http.ListenAndServe(s.cfg.ListenAddr, s)
}

// Helper to reduce memory usage: read multipart file into buffer (unused currently).
func readAllFile(f multipart.File) ([]byte, error) {
	defer f.Close()
	return io.ReadAll(f)
}
