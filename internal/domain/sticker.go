package domain

//easyjson:json
type Sticker struct {
	UID         string `json:"uid"`
	ImageURL    string `json:"image_url"`
	Description string `json:"description,omitempty"`
}

//easyjson:json
type StickerPack struct {
	UID       string    `json:"uid"`
	Name      string    `json:"name"`
	CoverURL  string    `json:"cover_url"`
	Published bool      `json:"published"`
	Installed bool      `json:"installed"`
	Stickers  []Sticker `json:"stickers"`
}

// SetStickerPackPublishedRequest содержит новый статус стикерпака.
//
//easyjson:json
type SetStickerPackPublishedRequest struct {
	Published *bool `json:"published"`
}
