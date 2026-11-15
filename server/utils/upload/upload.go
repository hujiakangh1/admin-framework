package upload

import (
	"fmt"
	"mime/multipart"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// OSS 对象存储接口
// Author [SliverHorn](https://github.com/SliverHorn)
// Author [ccfish86](https://github.com/ccfish86)
type OSS interface {
	UploadFile(file *multipart.FileHeader) (string, string, error)
	DeleteFile(key string) error
}

// NewOss OSS的实例化方法
// Author [SliverHorn](https://github.com/SliverHorn)
// Author [ccfish86](https://github.com/ccfish86)
func NewOss() OSS {
	oss, err := NewOssWithType(global.GVA_CONFIG.System.OssType)
	if err != nil {
		panic(err)
	}
	return oss
}

// NewOssWithType resolves the persisted backend exactly, without fallback.
func NewOssWithType(storageType string) (OSS, error) {
	switch storageType {
	case "local":
		return &Local{}, nil
	case "qiniu":
		return &Qiniu{}, nil
	case "tencent-cos":
		return &TencentCOS{}, nil
	case "aliyun-oss":
		return &AliyunOSS{}, nil
	case "huawei-obs":
		return HuaWeiObs, nil
	case "aws-s3":
		return &AwsS3{}, nil
	case "cloudflare-r2":
		return &CloudflareR2{}, nil
	case "minio":
		minioClient, err := GetMinio(global.GVA_CONFIG.Minio.Endpoint, global.GVA_CONFIG.Minio.AccessKeyId, global.GVA_CONFIG.Minio.AccessKeySecret, global.GVA_CONFIG.Minio.BucketName, global.GVA_CONFIG.Minio.UseSSL)
		if err != nil {
			return nil, fmt.Errorf("minio初始化失败: %w", err)
		}
		return minioClient, nil
	default:
		return nil, fmt.Errorf("不支持的文件存储类型: %q", storageType)
	}
}
