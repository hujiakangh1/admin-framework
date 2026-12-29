package response

import "time"

type VisitPage struct {
	Path     string    `json:"path"`
	Title    string    `json:"title"`
	ViewedAt time.Time `json:"viewedAt"`
}

type Visit struct {
	ID         uint        `json:"id"`
	StartedAt  time.Time   `json:"startedAt"`
	LastSeenAt time.Time   `json:"lastSeenAt"`
	Source     string      `json:"source"`   // 来源网站或应用
	LinkID     uint        `json:"linkId"`   // 0 表示不是专属链接带来的
	LinkName   string      `json:"linkName"` // 链接删除后仍保留名字
	Region     string      `json:"region"`   // 大概地区，未知时为空
	IP         string      `json:"ip"`
	Device     string      `json:"device"`
	Browser    string      `json:"browser"`
	Pages      []VisitPage `json:"pages"`
}

type VisitCount struct {
	Visitors int64 `json:"visitors"`
	Views    int64 `json:"views"`
}

type PopularPage struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Views int64  `json:"views"`
}

type VisitSummary struct {
	Today      VisitCount    `json:"today"`
	Last7Days  VisitCount    `json:"last7Days"`
	Last30Days VisitCount    `json:"last30Days"`
	Popular    []PopularPage `json:"popular"` // 近 30 天浏览最多的文章和案例
}

type VisitorLink struct {
	ID          uint       `json:"id"`
	Name        string     `json:"name"`
	Code        string     `json:"code"`        // 加在公开页面地址后面：?ref=代码
	Visits      int64      `json:"visits"`      // 最近 180 天的访问次数
	LastVisitAt *time.Time `json:"lastVisitAt"` // 没有访问时为 null
	CreatedAt   time.Time  `json:"createdAt"`
}

type VisitorLinkList struct {
	List []VisitorLink `json:"list"`
}
