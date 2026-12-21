package domain

type Sticker struct {
	UID         string `json:"uid"`
	ImageURL    string `json:"image_url"`
	Description string `json:"description,omitempty"`
}
type StickerPack struct {
	UID       string    `json:"uid"`
	Name      string    `json:"name"`
	CoverURL  string    `json:"cover_url"`
	Published bool      `json:"published"`
	Installed bool      `json:"installed"`
	Stickers  []Sticker `json:"stickers"`
}

// SetStickerPackPublishedRequest содержит новый статус стикерпака.
type SetStickerPackPublishedRequest struct {
	Published *bool `json:"published"`
}
