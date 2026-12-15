// Package events defines the message payloads exchanged over Kafka.
// Every event type here is the contract between a producer service and its
// consumers: the JSON field names are stable, because once messages exist
// in a topic log you cannot rewrite history — consumers written later must
// still be able to read events produced earlier.
package events

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// TopicOrderCreated is the Kafka topic announcing completed orders.
const TopicOrderCreated = "order.created"

// OrderItem mirrors one order line in the event payload. Product data is
// copied into the event rather than referenced by id only: the notification
// service must not call the product service back — events carry everything
// a consumer needs, so consumers stay decoupled.
type OrderItem struct {
	ProductID      string `json:"product_id"`
	ProductName    string `json:"product_name"`
	Quantity       int32  `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
}

// OrderCreated is published by the order service after an order is
// successfully persisted.
type OrderCreated struct {
	OrderID    string      `json:"order_id"`
	UserID     string      `json:"user_id"`
	Items      []OrderItem `json:"items"`
	TotalCents int64       `json:"total_cents"`
	CreatedAt  time.Time   `json:"created_at"`
}

// Encode serializes an event for the wire.
func (e OrderCreated) Encode() ([]byte, error) {
	body, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("encode %s event: %w", TopicOrderCreated, err)
	}
	return body, nil
}

// DecodeOrderCreated parses an event from the wire. Invalid payloads fail
// loudly: the consumer decides whether to skip or retry the message.
func DecodeOrderCreated(body []byte) (OrderCreated, error) {
	var e OrderCreated
	if err := json.NewDecoder(bytes.NewReader(body)).Decode(&e); err != nil {
		return OrderCreated{}, fmt.Errorf("decode %s event: %w", TopicOrderCreated, err)
	}
	return e, nil
}
