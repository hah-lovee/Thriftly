package postgres

import (
	"context"

	"github.com/hah-lovee/Thriftly/internal/image"
)

var allowedMIMETypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

func (s *Shop) UploadImage(ctx context.Context, img *image.Image) error {
	_, err := s.im.Upload(ctx, img.Name, img.File, img.Size, img.ContentType)
	return err
}
