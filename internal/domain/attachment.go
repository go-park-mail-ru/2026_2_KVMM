package domain

//easyjson:json
type Attachment struct {
	UID  string `json:"uid"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}
