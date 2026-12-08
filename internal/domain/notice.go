package domain

type NoticeTarget struct {
	ID       uint64 `json:"id"`
	Channel  string `json:"channel"`
	PostID   string `json:"post_id"`
	Identity string `json:"-"`
}
