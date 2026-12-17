package httpapi

import "github.com/hah-lovee/Thriftly/internal/shop"

type Handler struct {
	service      *shop.Service
	mediaBaseURL string
}

func NewHandler(service *shop.Service, mediaBaseURL string) *Handler {
	return &Handler{
		service:      service,
		mediaBaseURL: mediaBaseURL,
	}
}
