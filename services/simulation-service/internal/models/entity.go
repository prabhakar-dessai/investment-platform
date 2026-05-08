package models

import (
	"time"
)

type EntityType string

const (
	EntityTypePortfolioCompany EntityType = "portfolio_company"
	EntityTypeFund             EntityType = "fund"
	EntityTypeDeal             EntityType = "deal"
)

type Entity struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	EntityType EntityType `json:"entity_type"`
	CreatedAt  time.Time  `json:"created_at"`
}
