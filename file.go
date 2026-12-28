/************************************************************************************
 *
 * wumpkit, A Lightweight Go library for Discord API
 *
 * SPDX-License-Identifier: BSD-3-Clause
 *
 * Copyright 2025 Marouane Souiri
 *
 * Licensed under the BSD 3-Clause License.
 * See the LICENSE file for details.
 *
 ************************************************************************************/

package wumpkit

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

const maxImageFileSize = 25 << 20 // 25 MiB

var downloadHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
}

// File represents a file to be uploaded to Discord in multipart requests.
type File struct {
	// Name is the name of the file (including extension, e.g. "image.png").
	Name string

	// Description is an optional description (alt text) for the attachment (max 1024 characters).
	Description string

	// Reader contains the data of the file.
	Reader io.Reader

	// ContentType is the MIME type of the file. If empty, it will be sniffed or defaulted.
	ContentType string
}

// NewFile creates a new File from an io.Reader.
func NewFile(name string, reader io.Reader, description ...string) File {
	desc := ""
	if len(description) > 0 {
		desc = description[0]
	}
	return File{
		Name:        name,
		Reader:      reader,
		Description: desc,
	}
}

// NewFileFromDisk opens a file on disk and returns a File ready for upload.
func NewFileFromDisk(path string, description ...string) (File, error) {
	file, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	name := filepath.Base(path)
	desc := ""
	if len(description) > 0 {
		desc = description[0]
	}
	return File{
		Name:        name,
		Reader:      file,
		Description: desc,
	}, nil
}

// DownloadFile downloads a file from the given URL and saves it in the specified directory.
// The filename is derived from baseName and the Content-Type returned by the server.
// Returns the full path of the saved file.
func DownloadFile(ctx context.Context, url, baseName, dir string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if url == "" {
		return "", errors.New("URL is empty")
	}

	sanitizedBase := filepath.Base(baseName)
	if baseName == "" || sanitizedBase == "" || sanitizedBase == "." || sanitizedBase == ".." ||
		sanitizedBase != baseName || strings.Contains(baseName, "\\") {
		return "", fmt.Errorf("invalid base name %q", baseName)
	}

	cleanDir := filepath.Clean(dir)
	absDir, err := filepath.Abs(cleanDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve directory: %w", err)
	}

	reqGet, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create get request: %w", err)
	}
	respGet, err := downloadHTTPClient.Do(reqGet)
	if err != nil {
		if respGet != nil && respGet.Body != nil {
			_ = respGet.Body.Close()
		}
		return "", fmt.Errorf("failed to fetch file: %w", err)
	}
	defer func() { _ = respGet.Body.Close() }()

	if respGet.StatusCode < 200 || respGet.StatusCode >= 300 {
		return "", fmt.Errorf("failed to fetch file: status %d", respGet.StatusCode)
	}

	contentType := cmp.Or(respGet.Header.Get("Content-Type"), "application/octet-stream")

	exts, err := mime.ExtensionsByType(contentType)
	if err != nil || len(exts) == 0 || strings.ContainsAny(exts[0], "/\\") {
		exts = []string{filepath.Ext(sanitizedBase)}
	}
	ext := exts[0]

	name := strings.TrimSuffix(sanitizedBase, filepath.Ext(sanitizedBase))
	finalName := name + ext
	if finalName == "" || finalName == "." || finalName == ".." ||
		strings.ContainsAny(finalName, "/\\") {
		return "", fmt.Errorf("invalid destination filename %q", finalName)
	}

	fullPath := filepath.Join(cleanDir, finalName)
	absPath, err := filepath.Abs(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve destination path: %w", err)
	}
	rel, err := filepath.Rel(absDir, absPath)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("destination path escapes target directory: %q", finalName)
	}

	outFile, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %w", err)
	}

	if _, err = io.Copy(outFile, respGet.Body); err != nil {
		_ = outFile.Close()
		_ = os.Remove(fullPath)
		return "", fmt.Errorf("failed to write file: %w", err)
	}

	if err = outFile.Close(); err != nil {
		_ = os.Remove(fullPath)
		return "", fmt.Errorf("failed to close file: %w", err)
	}

	return fullPath, nil
}

// Base64Image represents a base64-encoded image data URI string.
type Base64Image = string

// NewImageFile reads an image file and returns its base64 data URI string.
//
// Example output: "data:image/png;base64,<base64-encoded-bytes>"
func NewImageFile(path string) (Base64Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open file: %w", err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat file: %w", err)
	}
	if info.IsDir() {
		return "", errors.New("path is a directory")
	}
	if info.Size() > maxImageFileSize {
		return "", fmt.Errorf("image file exceeds maximum size of %d bytes", maxImageFileSize)
	}

	data, err := io.ReadAll(io.LimitReader(f, maxImageFileSize+1))
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	if len(data) > maxImageFileSize {
		return "", fmt.Errorf("image file exceeds maximum size of %d bytes", maxImageFileSize)
	}

	mimeType := http.DetectContentType(data)
	if !strings.HasPrefix(mimeType, "image/") {
		return "", fmt.Errorf("not an image file: detected MIME type %s", mimeType)
	}

	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return "", fmt.Errorf("invalid image data: %w", err)
	}

	encoded := base64.StdEncoding.EncodeToString(data)
	return fmt.Sprintf("data:%s;base64,%s", mimeType, encoded), nil
}
