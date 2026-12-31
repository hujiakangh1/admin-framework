package shortage

import (
	"encoding/json"
	"time"
)

// Ask is one question about shortages with its answer. It can hold business
// data of the ERP, so it is shown to its user only and never logged.
type Ask struct {
	ID           uint      `gorm:"primarykey" json:"id"`
	Conversation string    `gorm:"size:36;not null;index;comment:对话编号" json:"conversation"`
	UserID       uint      `gorm:"not null;index;comment:提问人" json:"-"`
	Source       string    `gorm:"size:16;not null;comment:数据来源" json:"source"`
	Question     string    `gorm:"not null;comment:问题" json:"question"`
	Answer       string    `gorm:"comment:回答" json:"answer"`
	Status       string    `gorm:"size:16;not null;comment:状态 answered/fallback/canceled" json:"status"`
	Note         string    `gorm:"comment:说明" json:"note"`
	Model        string    `gorm:"comment:大模型名称，没有使用时为空" json:"model"`
	Calls        []AskCall `gorm:"serializer:json;comment:工具调用过程" json:"calls"`
	Millis       int64     `gorm:"comment:耗时毫秒" json:"millis"`
	CreatedAt    time.Time `json:"createdAt"`
}

func (Ask) TableName() string { return "shortage_asks" }

// AskCall is one use of a tool, as the page shows it.
type AskCall struct {
	Tool      string          `json:"tool"`
	Title     string          `json:"title"`
	By        string          `json:"by"`                             // model, or code for the fallback
	Arguments json.RawMessage `json:"arguments" swaggertype:"object"` // as the model wrote them
	Millis    int64           `json:"millis"`
	Rows      int             `json:"rows"`
	Documents []string        `json:"documents"`
	Error     string          `json:"error"`
}
