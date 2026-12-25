package domain

import "errors"

var ErrPresentationConflict = errors.New("presentation changed")

type PresentationAction struct {
	Action  string `json:"action"`
	Session string `json:"session"`
	UID     string `json:"uid"`
	Version string `json:"version"`
	Author  int64  `json:"author"`
}

type PresentationUser struct {
	UID    string `json:"uid"`
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	Bio    string `json:"bio,omitempty"`
}

type PresentationPage struct {
	Users    []PresentationUser `json:"users,omitempty"`
	Session  string             `json:"session"`
	Posts    []Post             `json:"posts"`
	Parents  []Post             `json:"parents"`
	Versions map[string]string  `json:"versions"`
	Blocked  map[int64]string   `json:"blocked,omitempty"`
	Next     string             `json:"next_cursor,omitempty"`
	More     bool               `json:"has_more"`
}

type PresentationUpdate struct {
	Session  string            `json:"session"`
	Approved map[string]string `json:"approved"`
	Revision string            `json:"revision,omitempty"`
}
