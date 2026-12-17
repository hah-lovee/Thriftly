package shop

import (
	"context"

	"github.com/hah-lovee/Thriftly/internal/storage"
)

type Storage interface {
	UploadImage(ctx context.Context, img *storage.Image) error
}
