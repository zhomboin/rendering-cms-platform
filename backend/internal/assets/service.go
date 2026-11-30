package assets

import (
	"errors"

	"rendering-cms-platform/backend/internal/uploadpolicy"
)

const (
	StatusActive   = "active"
	StatusArchived = "archived"
	StatusDeleted  = "deleted"
)

var allowedTypes = map[string]bool{
	"image/png":       true,
	"image/jpeg":      true,
	"image/webp":      true,
	"application/pdf": true,
	"text/plain":      true,
	"application/zip": true,
}

func ValidateUpload(filename string, contentType string, byteSize int) error {
	if filename == "" {
		return errors.New("文件名不能为空")
	}
	if !allowedTypes[contentType] {
		return errors.New("不支持该文件类型")
	}
	if byteSize <= 0 || byteSize > uploadpolicy.MaxBytes(contentType) {
		return errors.New("文件大小为零或超过该类型的上限")
	}
	return nil
}

func ValidAssetStatus(status string) bool {
	switch status {
	case StatusActive, StatusArchived, StatusDeleted:
		return true
	default:
		return false
	}
}
