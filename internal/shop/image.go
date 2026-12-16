package shop

import (
	"errors"
	"fmt"
	"io"
	"net/http"
)

const maxProductPhotos = 9

// ErrInvalidImage is returned when the uploaded file is not a supported image.
var ErrInvalidImage = errors.New("invalid image type")

var imageExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// detectImageType sniffs the image type by its content and returns the
// corresponding MIME type and file extension. The reader is rewound to the
// beginning on success.
func detectImageType(r io.ReadSeeker) (contentType, ext string, err error) {
	buf := make([]byte, 512)
	n, err := io.ReadFull(r, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", "", fmt.Errorf("read image header: %w", err)
	}

	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return "", "", fmt.Errorf("rewind image: %w", err)
	}

	contentType = http.DetectContentType(buf[:n])
	ext, ok := imageExtensions[contentType]
	if !ok {
		return "", "", ErrInvalidImage
	}

	return contentType, ext, nil
}
