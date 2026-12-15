package storage

import (
	"context"
	"mime/multipart"

	"github.com/minio/minio-go/v7"
)

type Image struct {
	Name        string
	File        multipart.File
	Size        int64
	ContentType string
}

var AllowedMIMETypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

func (s *ImageStorage) UploadImage(ctx context.Context, img *Image) error {
	_, err := s.client.PutObject(ctx, s.bucketName, img.Name, img.File, img.Size, minio.PutObjectOptions{
		ContentType: img.ContentType,
	})
	return err
}
