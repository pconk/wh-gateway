package graph

import (
	"wh-gateway/internal/client"
	"wh-gateway/internal/pb"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	AuthClient      pb.AuthServiceClient
	AuditClient     pb.AuditServiceClient
	WarehouseClient *client.WarehouseClient
}
