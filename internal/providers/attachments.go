package providers

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func readAttachmentData(attachment *DocumentAttachment) ([]byte, string, string, error) {
	if attachment == nil {
		return nil, "", "", fmt.Errorf("attachment is required")
	}

	filePath, err := filePathFromURI(attachment.URI)
	if err != nil {
		return nil, "", "", err
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", "", fmt.Errorf("read attachment file %q: %w", filePath, err)
	}

	filename := filepath.Base(filePath)
	contentType := strings.TrimSpace(attachment.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	return data, filename, contentType, nil
}
