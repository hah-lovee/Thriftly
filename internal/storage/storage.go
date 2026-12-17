package storage

import (
	"context"

	"github.com/minio/minio-go/v7"
)

type ImageStorage struct {
	client     *minio.Client
	bucketName string
}

func NewImageStorage(ctx context.Context, client *minio.Client, bucketName string) (*ImageStorage, error) {
	storage := ImageStorage{client: client, bucketName: bucketName}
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
