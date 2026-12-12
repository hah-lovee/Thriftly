package image

import (
	"context"
	"io"
	"mime/multipart"

	"github.com/minio/minio-go/v7"
)

type Image struct {
	Name        string
	File        multipart.File
	Size        int64
	ContentType string
}

type ImageStorage struct {
	client     *minio.Client
	bucketName string
}

func NewImageStorage(client *minio.Client, bucketName string) (*ImageStorage, error) {
	storage := ImageStorage{client: client, bucketName: bucketName}
	ctx := context.Background()
	exists, err := storage.client.BucketExists(ctx, storage.bucketName)
	if err != nil {
		return nil, err
	}

	if !exists {
		err = storage.client.MakeBucket(ctx, storage.bucketName, minio.MakeBucketOptions{})
		if err != nil {
			return nil, err
		}
	}

	return &storage, nil
}

// Inside your storage package (where lowercase `client` IS visible)
func (m *ImageStorage) Upload(ctx context.Context, objectName string, reader io.Reader, size int64, contentType string) (minio.UploadInfo, error) {
	return m.client.PutObject(ctx, m.bucketName, objectName, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
}
