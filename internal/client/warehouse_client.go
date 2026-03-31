package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"wh-gateway/internal/middleware"
)

// Tambahkan struct untuk mapping JSON yang jelas
type WarehouseItem struct {
	ID           int    `json:"id"`
	SKU          string `json:"sku"`
	Name         string `json:"name"`
	Stock        int    `json:"stock"`
	CategoryID   int    `json:"category_id"`
	CategoryName string `json:"category_name"`
}

type WarehouseClient struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewWarehouseClient(url string) *WarehouseClient {
	// Normalisasi: Tambahkan http:// jika skema protokol tidak ditemukan
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = "http://" + url
	}

	return &WarehouseClient{
		BaseURL: url,
		HTTPClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

func (c *WarehouseClient) AddHttpHeader(ctx context.Context, req *http.Request) {
	// Ambil token dari context dan teruskan sebagai Bearer token
	if token := middleware.GetToken(ctx); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	// Propagate Request ID for distributed tracing
	if reqID := middleware.GetRequestID(ctx); reqID != "" {
		req.Header.Set("X-Request-ID", reqID)
	}
}

func (c *WarehouseClient) GetItems(ctx context.Context, page, limit int) ([]WarehouseItem, error) {
	url := fmt.Sprintf("%s/items?page=%d&limit=%d", c.BaseURL, page, limit)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	c.AddHttpHeader(ctx, req)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream returned status: %d", resp.StatusCode)
	}

	var result struct {
		Data []WarehouseItem `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	return result.Data, nil
}

func (c *WarehouseClient) UpdateStock(ctx context.Context, itemID int, qty int, actionType, reason string) (bool, error) {
	url := fmt.Sprintf("%s/items/update-stock", c.BaseURL)

	payload, err := json.Marshal(map[string]interface{}{
		"item_id":  itemID,
		"quantity": qty,
		"type":     actionType,
		"reason":   reason,
	})
	if err != nil {
		return false, fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(payload))
	if err != nil {
		return false, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	c.AddHttpHeader(ctx, req)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("upstream error: %d", resp.StatusCode)
	}

	return true, nil
}
