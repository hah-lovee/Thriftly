package shop

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"time"

	"github.com/google/uuid"

	"github.com/hah-lovee/Thriftly/internal/product"
	"github.com/hah-lovee/Thriftly/internal/shipment"
	"github.com/hah-lovee/Thriftly/internal/storage"
)

type CreateProductInput struct {
	Name         string `json:"name"`
	PriceKopecks int64  `json:"priceKopecks"`
	Production   string `json:"production"`
	Description  string `json:"description"`
}

type Service struct {
	repo    Repository
	storage Storage
}

func NewService(repo Repository, storage Storage) *Service {
	return &Service{repo: repo, storage: storage}
}

/*
Получает дату завоза.
Генерирует UUID для нового завоза.
Создаёт доменный объект через конструктор из пакета shipment.
Сохраняет его через Repository.CreateShipment.
Возвращает созданный завоз либо ошибку.
*/
func (s *Service) CreateShipment(ctx context.Context, date time.Time) (*shipment.Shipment, error) {
	uuid := shipment.GenUUID()
	sh, err := shipment.New(uuid, date)
	if err != nil {
		return nil, fmt.Errorf("service: create shipment: %w", err)
	}

	if err = s.repo.CreateShipment(ctx, sh); err != nil {
		return nil, fmt.Errorf("service: create shipment: %w", err)
	}

	return sh, nil
}

/*
Получает shipmentID и данные товара.
Генерирует UUID товара.
Создаёт товар через product.New.
Если конструктор вернул ошибку — не обращается к репозиторию.
Если товар успешно создан — сохраняет его через Repository.CreateProduct.
Возвращает созданный товар либо ошибку.
*/
func (s *Service) CreateProduct(ctx context.Context, shipmentID shipment.ID, input CreateProductInput) (*product.Product, error) {
	uuid := product.GenUUID()
	item, err := product.New(uuid, input.Name, input.PriceKopecks, input.Production, input.Description, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("service: create product: %w", err)
	}

	if err = s.repo.CreateProduct(ctx, item); err != nil {
		return nil, fmt.Errorf("service: create product: %w", err)
	}
	return item, nil
}

/*
Получает productID.
Получает текущее время.
Вызывает Repository.GetProduct.
Возвращает найденный товар вместе с флагом HasActiveBooking либо ошибку.
*/
func (s *Service) GetProduct(ctx context.Context, id product.ProductID) (ProductListItem, error) {

	now := time.Now()
	p, err := s.repo.GetProduct(ctx, id, now)
	if err != nil {
		return ProductListItem{}, fmt.Errorf("service: get product: %w", err)
	}
	return p, nil
}

/*
Получает параметры пагинации limit и offset.
Получает текущее время.
Передаёт фильтр и время в Repository.ListProducts.
Возвращает результат репозитория.
*/
func (s *Service) ListProducts(ctx context.Context, filter ProductFilter) (ProductListResult, error) {

	now := time.Now()
	list, err := s.repo.ListProducts(ctx, filter, now)
	if err != nil {
		return ProductListResult{}, fmt.Errorf("service: list products: %w", err)
	}
	return list, nil
}

func (s *Service) UploadImage(ctx context.Context, id product.ProductID, file multipart.File, header *multipart.FileHeader) (*storage.Image, error) {
	p, err := s.GetProduct(ctx, id)
	if err != nil {
		return nil, err
	}
	if len(p.Product.Photos()) >= maxProductPhotos {
		return nil, product.ErrTooMuchPhotos
	}

	contentType, ext, err := detectImageType(file)
	if err != nil {
		return nil, fmt.Errorf("service: detect image type: %w", err)
	}

	img := storage.Image{
		Name:        uuid.New().String() + ext,
		File:        file,
		Size:        header.Size,
		ContentType: contentType,
	}

	if err = s.repo.AddImageToProduct(ctx, id, img.Name); err != nil {
		if errors.Is(err, product.ErrProductNotFound) {
			return nil, product.ErrProductNotFound
		}
		return nil, fmt.Errorf("service: add image to product: %w", err)
	}

	if err := s.storage.UploadImage(ctx, &img); err != nil {
		return nil, fmt.Errorf("service: upload image: %w", err)
	}

	return &img, nil
}
