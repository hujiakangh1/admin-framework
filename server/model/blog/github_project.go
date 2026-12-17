package blog

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

const (
	SyncStatusPending  = "pending"
	SyncStatusOK       = "ok"
	SyncStatusNotFound = "not_found"
	SyncStatusFailed   = "failed"

	SyncErrorRateLimited = "rate_limited"
	SyncErrorNetwork     = "network"
	SyncErrorBadResponse = "bad_response"
	// SyncErrorForbidden is a 403 that is not a rate limit, such as a
	// repository GitHub has blocked.
	SyncErrorForbidden = "forbidden"
)

// GitHubProject keeps admin-maintained columns apart from columns written only
// by GitHub sync, so a sync never overwrites an admin edit.
type GitHubProject struct {
	global.GVA_MODEL
	Platform          string `gorm:"size:16;not null;default:'github';index"`
	Owner             string `gorm:"size:39;not null"`
	Repo              string `gorm:"size:100;not null"`
	FullNameKey       string `gorm:"size:140;not null;uniqueIndex"`
	CustomDescription string `gorm:"size:300;not null;default:''"`
	SortOrder         int    `gorm:"not null;default:0;index"`
	IsPublic          bool   `gorm:"not null;default:false;index"`
	Featured          bool   `gorm:"not null;default:false;index"`

	GitHubDescription string   `gorm:"column:github_description;size:500;not null;default:''"`
	Language          string   `gorm:"size:64;not null;default:''"`
	Stars             int      `gorm:"not null;default:0"`
	Forks             int      `gorm:"not null;default:0"`
	TopicsJSON        LongText `gorm:"not null;default:('[]')"`
	HomepageURL       string   `gorm:"size:1024;not null;default:''"`
	Archived          bool     `gorm:"not null;default:false"`
	PushedAt          *time.Time
	SyncStatus        string `gorm:"size:16;not null;default:pending;index"`
	SyncError         string `gorm:"size:32;not null;default:''"`
	SyncedAt          *time.Time
	LastAttemptAt     *time.Time
}

func (GitHubProject) TableName() string { return "blog_github_projects" }
