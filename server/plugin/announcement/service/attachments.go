package service

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	files "github.com/flipped-aurora/gin-vue-admin/server/model/example"
	fileService "github.com/flipped-aurora/gin-vue-admin/server/service/example"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type announcementAttachment struct {
	FileID uint   `json:"fileId,omitempty"`
	Name   string `json:"name"`
	URL    string `json:"url"`
}

func normalizeAttachments(tx *gorm.DB, raw datatypes.JSON) (datatypes.JSON, []uint, error) {
	var attachments []announcementAttachment
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &attachments); err != nil {
			return nil, nil, errors.New("附件列表格式无效")
		}
	}
	if len(attachments) > 30 {
		return nil, nil, errors.New("公告附件最多30个")
	}
	ids := make([]uint, 0, len(attachments))
	for index := range attachments {
		attachment := &attachments[index]
		if attachment.FileID > 0 {
			var file files.ExaFileUploadAndDownload
			if err := tx.First(&file, attachment.FileID).Error; err != nil {
				return nil, nil, fileService.ErrFileUnavailable
			}
			attachment.Name, attachment.URL = file.Name, file.Url
			ids = append(ids, file.ID)
			continue
		}
		// Keep historical name/url attachments readable without granting trust to
		// a client-controlled key. Managed URLs are still associated if resolvable.
		parsed, err := url.Parse(attachment.URL)
		if err != nil || attachment.URL == "" || parsed.User != nil || strings.HasPrefix(attachment.URL, "//") || strings.ContainsAny(attachment.URL, "\\\r\n") || (parsed.IsAbs() && parsed.Scheme != "https" && parsed.Scheme != "http") || strings.Contains("/"+parsed.Path+"/", "/../") {
			return nil, nil, errors.New("附件地址无效")
		}
		var file files.ExaFileUploadAndDownload
		err = tx.Where("url = ? AND is_server_uploaded = ?", attachment.URL, true).First(&file).Error
		if err == nil {
			attachment.FileID = file.ID
			ids = append(ids, file.ID)
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, err
		}
	}
	if attachments == nil {
		attachments = []announcementAttachment{}
	}
	canonical, err := json.Marshal(attachments)
	return datatypes.JSON(canonical), ids, err
}

func announcementActor(actors []uint) uint {
	if len(actors) > 0 {
		return actors[0]
	}
	return 0
}
