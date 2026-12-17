package shop

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/storage"
	"github.com/stretchr/testify/require"
)

type fakeRepository struct {
	product   ProductListItem
	getErr    error
	addErr    error
	getCalls  int
	addCalls  int
	addedID   product.ProductID
	addedName string
}

func (f *fakeRepository) CreateShipment(context.Context, *shipment.Shipment) error {
	return nil
}

func (f *fakeRepository) CreateProduct(context.Context, *product.Product) error {
	return nil
}

func (f *fakeRepository) ListProducts(context.Context, ProductFilter, time.Time) (ProductListResult, error) {
	return ProductListResult{}, nil
}

func (f *fakeRepository) GetProduct(context.Context, product.ProductID, time.Time) (ProductListItem, error) {
	f.getCalls++
	return f.product, f.getErr
}

func (f *fakeRepository) AddImageToProduct(_ context.Context, id product.ProductID, name string) error {
	f.addCalls++
	f.addedID = id
	f.addedName = name
	return f.addErr
}

func (f *fakeRepository) CreateBookingIfFree(context.Context, *product.Booking, time.Time) error {
	return nil
}

func (f *fakeRepository) UpdateBooking(context.Context, product.BookingID, func(*product.Booking) error) (*product.Booking, error) {
	return nil, nil
}

func (f *fakeRepository) ListBookings(context.Context, BookingFilter, time.Time) (BookingListResult, error) {
	return BookingListResult{}, nil
}

type fakeStorage struct {
	uploadErr error
	calls     int
	image     *storage.Image
	content   []byte
}

func (f *fakeStorage) UploadImage(_ context.Context, img *storage.Image) error {
	f.calls++
	f.image = img
	if img != nil && img.File != nil {
		content, err := io.ReadAll(img.File)
		if err != nil {
			return err
		}
		f.content = content
	}
	return f.uploadErr
}

type memoryFile struct {
	*bytes.Reader
}

func (memoryFile) Close() error { return nil }

var (
	jpegData = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01")
	pngData  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	webpData = []byte("RIFF\x00\x00\x00\x00WEBPVP")
)

func newTestProduct(t *testing.T, photos []string) *product.Product {
	t.Helper()

	p, err := product.New(
		product.ProductID("550e8400-e29b-41d4-a716-446655440301"),
		"Test Product",
		1000,
		"production info",
		"description",
		shipment.ID("550e8400-e29b-41d4-a716-446655440302"),
	)
	require.NoError(t, err)

	if photos == nil {
		return p
	}
	return product.RestoreProduct(
		p.ID(), p.Name(), p.PriceKopecks(), p.Production(), p.Description(),
		p.IsSold(), p.ShipmentID(), photos,
	)
}

func uploadFile(
	t *testing.T,
	svc *Service,
	id product.ProductID,
	content []byte,
	filename string,
	contentType string,
) (*storage.Image, error) {
	t.Helper()

	header := &multipart.FileHeader{
		Filename: filename,
		Size:     int64(len(content)),
		Header:   textproto.MIMEHeader{"Content-Type": []string{contentType}},
	}
	return svc.UploadImage(context.Background(), id, memoryFile{bytes.NewReader(content)}, header)
}

func TestServiceUploadImage_ProductNotFound(t *testing.T) {
	repo := &fakeRepository{getErr: product.ErrProductNotFound}
	st := &fakeStorage{}
	svc := NewService(repo, st, time.Hour)

	img, err := uploadFile(t, svc, newTestProduct(t, nil).ID(), jpegData, "photo.jpg", "image/jpeg")

	require.ErrorIs(t, err, product.ErrProductNotFound)
	require.Nil(t, img)
	require.Equal(t, 0, repo.addCalls)
	require.Equal(t, 0, st.calls)
}

func TestServiceUploadImage_GetProductError(t *testing.T) {
	errDB := errors.New("database is down")
	repo := &fakeRepository{getErr: errDB}
	st := &fakeStorage{}
	svc := NewService(repo, st, time.Hour)

	img, err := uploadFile(t, svc, newTestProduct(t, nil).ID(), jpegData, "photo.jpg", "image/jpeg")

	require.ErrorIs(t, err, errDB)
	require.Nil(t, img)
	require.Equal(t, 0, repo.addCalls)
	require.Equal(t, 0, st.calls)
}

func TestServiceUploadImage_InvalidImageType(t *testing.T) {
	repo := &fakeRepository{product: ProductListItem{Product: newTestProduct(t, nil)}}
	st := &fakeStorage{}
	svc := NewService(repo, st, time.Hour)

	img, err := uploadFile(t, svc, repo.product.Product.ID(), []byte("not an image"), "photo.jpg", "image/jpeg")

	require.ErrorIs(t, err, ErrInvalidImage)
	require.Nil(t, img)
	require.Equal(t, 0, repo.addCalls)
	require.Equal(t, 0, st.calls)
}

func TestServiceUploadImage_UsesDetectedType(t *testing.T) {
	tests := []struct {
		name       string
		content    []byte
		wantType   string
		wantExt    string
		clientName string
		clientType string
	}{
		{
			name:       "jpeg",
			content:    jpegData,
			wantType:   "image/jpeg",
			wantExt:    ".jpg",
			clientName: "photo.html",
			clientType: "text/html",
		},
		{
			name:       "png",
			content:    pngData,
			wantType:   "image/png",
			wantExt:    ".png",
			clientName: "photo.jpg",
			clientType: "image/jpeg",
		},
		{
			name:       "webp",
			content:    webpData,
			wantType:   "image/webp",
			wantExt:    ".webp",
			clientName: "photo.gif",
			clientType: "image/gif",
		},
		{
			name:       "jpeg larger than sniff buffer",
			content:    append(append([]byte{}, jpegData...), bytes.Repeat([]byte{0}, 1024)...),
			wantType:   "image/jpeg",
			wantExt:    ".jpg",
			clientName: "photo.html",
			clientType: "text/html",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := newTestProduct(t, nil)
			repo := &fakeRepository{product: ProductListItem{Product: p}}
			st := &fakeStorage{}
			svc := NewService(repo, st, time.Hour)

			img, err := uploadFile(t, svc, p.ID(), tt.content, tt.clientName, tt.clientType)

			require.NoError(t, err)
			require.NotNil(t, img)
			require.Equal(t, tt.wantType, img.ContentType)
			require.True(t, strings.HasSuffix(img.Name, tt.wantExt))
			require.NotContains(t, img.Name, ".html")
			require.Equal(t, 1, repo.addCalls)
			require.Equal(t, p.ID(), repo.addedID)
			require.Equal(t, img.Name, repo.addedName)
			require.Equal(t, 1, st.calls)
			require.Same(t, img, st.image)
			require.Equal(t, tt.content, st.content)
		})
	}
}

func TestServiceUploadImage_TooManyPhotos(t *testing.T) {
	photos := make([]string, maxProductPhotos)
	for i := range photos {
		photos[i] = "photo.jpg"
	}
	p := newTestProduct(t, photos)
	repo := &fakeRepository{product: ProductListItem{Product: p}}
	st := &fakeStorage{}
	svc := NewService(repo, st, time.Hour)

	img, err := uploadFile(t, svc, p.ID(), jpegData, "photo.jpg", "image/jpeg")

	require.ErrorIs(t, err, product.ErrTooMuchPhotos)
	require.Nil(t, img)
	require.Equal(t, 0, repo.addCalls)
	require.Equal(t, 0, st.calls)
}

func TestServiceUploadImage_AddImageError(t *testing.T) {
	errAdd := errors.New("insert failed")
	p := newTestProduct(t, nil)
	repo := &fakeRepository{
		product: ProductListItem{Product: p},
		addErr:  errAdd,
	}
	st := &fakeStorage{}
	svc := NewService(repo, st, time.Hour)

	img, err := uploadFile(t, svc, p.ID(), jpegData, "photo.jpg", "image/jpeg")

	require.ErrorIs(t, err, errAdd)
	require.Nil(t, img)
	require.Equal(t, 1, repo.addCalls)
	require.Equal(t, 0, st.calls)
}

func TestServiceUploadImage_StorageError(t *testing.T) {
	errUpload := errors.New("minio is down")
	p := newTestProduct(t, nil)
	repo := &fakeRepository{product: ProductListItem{Product: p}}
	st := &fakeStorage{uploadErr: errUpload}
	svc := NewService(repo, st, time.Hour)

	img, err := uploadFile(t, svc, p.ID(), jpegData, "photo.jpg", "image/jpeg")

	require.ErrorIs(t, err, errUpload)
	require.Nil(t, img)
	require.Equal(t, 1, repo.addCalls)
	require.Equal(t, 1, st.calls)
}
