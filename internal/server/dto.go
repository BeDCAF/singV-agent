package server

import "time"

type ErrorDTO struct {
	Message string    `json:"message"`
	Time    time.Time `json:"time"`
}

type StatusDTO struct {
	Running bool      `json:"running"`
	Time    time.Time `json:"time"`
}
