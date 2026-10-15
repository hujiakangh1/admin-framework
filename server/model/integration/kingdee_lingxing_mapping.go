package integration

import "github.com/flipped-aurora/gin-vue-admin/server/global"

type KingdeeLingxingMapping struct {
	global.GVA_MODEL
	MappingType  string `json:"mappingType" form:"mappingType" gorm:"size:64;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:1;comment:映射类型"`
	SourceSystem string `json:"sourceSystem" form:"sourceSystem" gorm:"size:32;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:2;comment:来源系统"`
	SourceCode   string `json:"sourceCode" form:"sourceCode" gorm:"size:100;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:3;comment:来源编码"`
	SourceName   string `json:"sourceName" form:"sourceName" gorm:"size:255;comment:来源名称"`
	TargetSystem string `json:"targetSystem" form:"targetSystem" gorm:"size:32;not null;uniqueIndex:idx_kdlx_mapping_identity,priority:4;comment:目标系统"`
	TargetCode   string `json:"targetCode" form:"targetCode" gorm:"size:100;not null;comment:目标编码"`
	TargetName   string `json:"targetName" form:"targetName" gorm:"size:255;comment:目标名称"`
	ProfileID    string `json:"profileId" form:"profileId" gorm:"size:64;uniqueIndex:idx_kdlx_mapping_identity,priority:5;comment:配置组合标识"`
	IsActive     bool   `json:"isActive" form:"isActive" gorm:"comment:是否启用"`
	Remark       string `json:"remark" form:"remark" gorm:"size:500;comment:备注"`
}

func (KingdeeLingxingMapping) TableName() string {
	return "kdlx_mappings"
}
