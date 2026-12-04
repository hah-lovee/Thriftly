package httpapi

import "github.com/hah-lovee/Thriftly/internal/shop"

type Handler struct {
	service *shop.Service
}

func NewHandler(service *shop.Service) *Handler {
	return &Handler{
		service: service,
	}
}
