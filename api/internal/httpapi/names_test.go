package httpapi

import (
	"github.com/ijames123456/marketplace/api/internal/httpapi/accounts"
	"github.com/ijames123456/marketplace/api/internal/httpapi/httpx"
	"github.com/ijames123456/marketplace/api/internal/httpapi/products"
)

// Short names for the types and values the tests assert on.
type (
	problem      = httpx.Problem
	productDTO   = products.Product
	listResponse = products.ListResponse
)

const (
	maxBodyBytes  = httpx.MaxBodyBytes
	sessionCookie = accounts.SessionCookie
)

var (
	withRequestID = httpx.WithRequestID
	requestID     = httpx.RequestID
)
