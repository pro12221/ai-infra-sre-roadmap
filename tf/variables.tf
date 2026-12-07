# -----------------------------------------------------------------------------
# 密钥
# -----------------------------------------------------------------------------

variable "public_key" {
  description = "UCloud API 的 PublicKey。写在 terraform.tfvars 里，或者用环境变量 UCLOUD_PUBLIC_KEY 提供。"
  type        = string
  sensitive   = true
  default     = null
}

variable "private_key" {
  description = "UCloud API 的 PrivateKey。写在 terraform.tfvars 里，或者用环境变量 UCLOUD_PRIVATE_KEY 提供。"
  type        = string
  sensitive   = true
  default     = null
}

# -----------------------------------------------------------------------------
# 位置
# -----------------------------------------------------------------------------

variable "region" {
  description = "地域。你现有的云主机都在 cn-bj2。"
  type        = string
  default     = "cn-bj2"
}

variable "zone" {
  description = "GPU 节点所在的可用区，三个 Master 默认也建在这里。2026-12-07 查到 cn-bj2 的 GPU 库存：3090 只有 cn-bj2-02 有，T4S 和 2080Ti 在 cn-bj2-02 和 cn-bj2-05。换了可用区就要重新查 gpu_image_id，镜像 ID 每个可用区不一样。"
  type        = string
  default     = "cn-bj2-02"
}

variable "master_zones" {
  description = "三个 Master 所在的可用区。不填时三个 Master 都建在 zone 这一个可用区；要跨可用区高可用就填三个不同的可用区。"
  type        = list(string)
  default     = []

  validation {
    condition     = length(var.master_zones) == 0 || length(var.master_zones) == 3
    error_message = "master_zones 要么不填，要么恰好填三个可用区。"
  }
}

variable "project_id" {
  description = "项目 ID。插件要求必填。默认值是你账号的默认项目（从现有云主机的元数据里查到的）。"
  type        = string
  default     = "org-j41zws"
}

# -----------------------------------------------------------------------------
# 集群
# -----------------------------------------------------------------------------

variable "cluster_name" {
  description = "集群名称。VPC 和子网也用这个名字当业务组。"
  type        = string
  default     = "ai-infra-lab"
}

variable "k8s_version" {
  description = "Kubernetes 版本，必填，写成三段版本号。2026-12-07 查到 cn-bj2 可选 1.36.5、1.34.5、1.32.8，以最新查询为准：ucloud uk8s version list --region cn-bj2（也可以在控制台的建集群页面看）。"
  type        = string

  validation {
    condition     = can(regex("^[0-9]+\\.[0-9]+\\.[0-9]+$", var.k8s_version))
    error_message = "k8s_version 请写成三段版本号，例如 1.34.5。"
  }
}

variable "node_password" {
  description = "三个 Master 和 GPU 节点的登录密码。8 到 30 位，同时包含大写字母、小写字母和数字；特殊字符只能用 ()~!@#$%^&*-+=_|{}[]:;'<>,.?/ 。"
  type        = string
  sensitive   = true

  validation {
    condition     = length(var.node_password) >= 8 && length(var.node_password) <= 30
    error_message = "密码长度必须是 8 到 30 位。"
  }

  validation {
    condition     = length(regexall("[A-Z]", var.node_password)) > 0 && length(regexall("[a-z]", var.node_password)) > 0 && length(regexall("[0-9]", var.node_password)) > 0
    error_message = "密码必须同时包含大写字母、小写字母和数字。"
  }
}

variable "charge_type" {
  description = "付费方式：dynamic 按小时（需要账号已开通按时付费），month 按月，year 按年。"
  type        = string
  default     = "dynamic"

  validation {
    condition     = contains(["dynamic", "month", "year"], var.charge_type)
    error_message = "charge_type 只能是 dynamic、month 或 year。"
  }
}

variable "vpc_cidr" {
  description = "新建 VPC 的网段。"
  type        = string
  default     = "10.20.0.0/16"
}

variable "subnet_cidr" {
  description = "新建子网的网段，Master、GPU 节点和 Pod 都在这个子网里。"
  type        = string
  default     = "10.20.1.0/24"
}

variable "service_cidr" {
  description = "Service 网段，不能和 vpc_cidr 重叠。"
  type        = string
  default     = "172.16.0.0/16"
}

variable "enable_external_api_server" {
  description = "是否开放外网 APIServer。开放后会额外购买一个外网负载均衡和弹性 IP。默认关闭：从 GPU 节点用内网地址管理集群。注意：改这项要重建整个集群。"
  type        = bool
  default     = false
}

# -----------------------------------------------------------------------------
# Master
# -----------------------------------------------------------------------------

variable "master_machine_type" {
  description = "Master 的机型：N 普通型，O 快杰型。"
  type        = string
  default     = "N"
}

variable "master_cpu" {
  description = "每个 Master 的核数，最少 2。"
  type        = number
  default     = 2
}

variable "master_memory" {
  description = "每个 Master 的内存，单位 MB，最少 4096。"
  type        = number
  default     = 4096
}

# -----------------------------------------------------------------------------
# GPU 节点
# -----------------------------------------------------------------------------

variable "gpu_type" {
  description = "GPU 型号。2026-12-07 查到 cn-bj2 能买到的只有三种：3090（24 GB 显存）、T4S（16 GB）、2080Ti（11 GB）；V100、P40、K80、A800 都没有。最新可选值以控制台建集群页面为准。vLLM 方面：T4S 只能运行 vLLM 0.19.1；3090 可以运行更新版本的 vLLM。"
  type        = string
  default     = "3090"
}

variable "gpu_per_node" {
  description = "GPU 节点上的 GPU 卡数。"
  type        = number
  default     = 1
}

variable "gpu_node_cpu" {
  description = "GPU 节点的核数。必须和 gpu_type 是一组可购买的规格。2026-12-07 查到的组合：3090 单卡是 16 核，内存 32 或 64 GB；T4S 单卡是 4、8 或 10 核，内存 8 到 64 GB。查法：ucloud api --Action GetUK8SAvailableInstanceTypes --Region cn-bj2 --ProjectId org-j41zws"
  type        = number
  default     = 16
}

variable "gpu_node_memory" {
  description = "GPU 节点的内存，单位 MB，必须是 1024 的倍数。必须和 gpu_type 是一组可购买的规格。"
  type        = number
  default     = 32768
}

variable "gpu_image_id" {
  description = "GPU 节点的镜像 ID。不填时由 UCloud 自动选一个基础镜像，不保证带 NVIDIA 驱动，所以建议填。镜像 ID 每个可用区不一样，查法：ucloud uk8s image list --region cn-bj2 --zone cn-bj2-02。2026-12-07 查到 cn-bj2-02 的 Ubuntu 24.04 GPU 镜像是 uimage-1y7ucgm3qq06，自带 NVIDIA 驱动 595.71.05 和 CUDA 13.2。"
  type        = string
  default     = null
}

variable "gpu_node_boot_disk_size" {
  description = "GPU 节点的系统盘，单位 GB。要放下十几个 GB 的推理服务镜像，所以默认给 100。"
  type        = number
  default     = 100
}

variable "gpu_node_data_disk_size" {
  description = "GPU 节点的数据盘，单位 GB。0 表示不要数据盘。"
  type        = number
  default     = 0
}

variable "gpu_node_bind_eip" {
  description = "是否给 GPU 节点绑定弹性 IP。绑定了才能从你的电脑直接 SSH 上去。"
  type        = bool
  default     = true
}

variable "gpu_node_eip_bandwidth" {
  description = "弹性 IP 的带宽上限，单位 Mbps。按流量计费，带宽上限不影响每小时的费用，只影响下载速度，所以给 100，拉推理服务镜像时快一些。"
  type        = number
  default     = 100
}
