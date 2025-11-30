package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/h2non/bimg"
	"github.com/spf13/viper"
)

func main() {
	viper.SetConfigFile("config.yml")
	if err := viper.ReadInConfig(); err != nil {
		log.Printf("Warning: failed to read config file: %v", err)
	}

	http.HandleFunc("/image", handleImage)

	port := viper.GetInt("server.port")
	addr := fmt.Sprintf(":%d", port)
	log.Printf("Server starting on %s", addr)
	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}

func getImageInfo(r *http.Request) (width int, height int, quality int, format string) {
	var err error

	defaultWidth := viper.GetInt("image.default_width")
	width, err = parseIntQuery(r.URL.Query().Get("w"), defaultWidth)
	if err != nil {
		width = defaultWidth
	}
	defaultHeight := viper.GetInt("image.default_height")
	height, err = parseIntQuery(r.URL.Query().Get("h"), defaultHeight)
	if err != nil {
		height = defaultHeight
	}
	defaultQuality := viper.GetInt("image.default_quality")
	quality, err = parseIntQuery(r.URL.Query().Get("q"), defaultQuality)
	if err != nil || quality < 1 || quality > 100 {
		quality = defaultQuality
	}
	defaultFormat := viper.GetString("image.default_format")
	format = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "" {
		format = defaultFormat
	}
	return width, height, quality, format
}

func getImageData(imageURL string) ([]byte, error) {
	httpClient := &http.Client{
		Timeout: viper.GetDuration("fetch.timeout_ms") * time.Millisecond,
	}

	req, err := http.NewRequest(http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch remote image: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("remote server returned error: %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

func processImage(original []byte, width int, height int, quality int, format string) ([]byte, string, error) {
	if len(original) == 0 {
		return nil, "", fmt.Errorf("empty response body from remote server")
	}

	img := bimg.NewImage(original)

	var imgType bimg.ImageType
	var contentType string

	switch format {
	case "jpg", "jpeg":
		imgType = bimg.JPEG
		contentType = "image/jpeg"
	case "png":
		imgType = bimg.PNG
		contentType = "image/png"
	case "webp":
		imgType = bimg.WEBP
		contentType = "image/webp"
	default:
		origType := bimg.DetermineImageType(original)
		if origType == bimg.UNKNOWN {
			imgType = bimg.WEBP
			contentType = "image/webp"
		} else {
			imgType = origType
			contentType = mapImageTypeToContentType(origType)
		}
	}

	options := bimg.Options{
		Width:   width,
		Height:  height,
		Quality: quality,
		Type:    imgType,
	}

	processed, err := img.Process(options)
	if err != nil {
		return nil, "", fmt.Errorf("failed to process image: %w", err)
	}

	return processed, contentType, nil
}

func handleImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	imageURL := r.URL.Query().Get("url")
	if imageURL == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "missing required query parameter: url",
		})
		return
	}

	width, height, quality, format := getImageInfo(r)

	imageData, err := getImageData(imageURL)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "failed to fetch remote image",
		})
		return
	}

	processed, contentType, err := processImage(imageData, width, height, quality, format)

	if err != nil {
		log.Printf("failed to process image: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"error": "failed to process image",
		})
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(processed)
}

func parseIntQuery(value string, defaultVal int) (int, error) {
	if value == "" {
		return defaultVal, nil
	}
	return strconv.Atoi(value)
}

func mapImageTypeToContentType(t bimg.ImageType) string {
	switch t {
	case bimg.JPEG:
		return "image/jpeg"
	case bimg.PNG:
		return "image/png"
	case bimg.WEBP:
		return "image/webp"
	case bimg.GIF:
		return "image/gif"
	default:
		return "application/octet-stream"
	}
}
