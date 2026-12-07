terraform {
  required_version = ">= 1.6.0"

  required_providers {
    ucloud = {
      source  = "ucloud/ucloud"
      version = "1.51.0" # 固定版本：本机镜像里只有这一个版本，升级前先按 README 重建镜像
    }
  }
}
