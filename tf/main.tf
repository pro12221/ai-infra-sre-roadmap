# 网络单独建一套，和你现有云主机所在的网络隔离开（UK8S 官方也建议集群用新的 VPC）。
resource "ucloud_vpc" "uk8s" {
  name        = var.cluster_name
  tag         = var.cluster_name
  cidr_blocks = [var.vpc_cidr]
}

resource "ucloud_subnet" "uk8s" {
  name       = var.cluster_name
  tag        = var.cluster_name
  cidr_block = var.subnet_cidr
  vpc_id     = ucloud_vpc.uk8s.id
}

# UK8S 专有版集群：三个 Master 高可用，由 UCloud 托管，你不需要也不能登录 Master。
resource "ucloud_uk8s_cluster" "lab" {
  name                       = var.cluster_name
  tag                        = var.cluster_name
  vpc_id                     = ucloud_vpc.uk8s.id
  subnet_id                  = ucloud_subnet.uk8s.id
  service_cidr               = var.service_cidr
  password                   = var.node_password
  charge_type                = var.charge_type
  k8s_version                = var.k8s_version
  enable_external_api_server = var.enable_external_api_server

  # 删除集群时一并删除节点上的云盘，避免残留继续计费
  delete_disks_with_instance = true

  master {
    # UK8S 固定建三个 Master。不特别指定时，三个都建在同一个可用区
    availability_zones = length(var.master_zones) == 3 ? var.master_zones : [var.zone, var.zone, var.zone]
    machine_type       = var.master_machine_type
    cpu                = var.master_cpu
    memory             = var.master_memory
  }

  # GPU 节点。注意：这个插件只支持在创建集群时用 worker 块声明 GPU 节点，
  # 单独的 ucloud_uk8s_node / ucloud_uk8s_node_group 资源没有 GPU 参数；
  # 而且修改 worker 块会导致整个集群被重建。
  worker {
    availability_zone = var.zone
    name_prefix       = "gpu"
    machine_type      = "G" # G 表示 GPU 机型
    cpu               = var.gpu_node_cpu
    memory            = var.gpu_node_memory
    count             = 1
    gpu               = var.gpu_per_node
    gpu_type          = var.gpu_type
    image_id          = var.gpu_image_id
    boot_disk_size    = var.gpu_node_boot_disk_size
    data_disk_size    = var.gpu_node_data_disk_size

    labels = {
      role = "gpu"
    }

    # 绑定弹性 IP，这样才能从你的电脑 SSH 到 GPU 节点
    dynamic "network_interface" {
      for_each = var.gpu_node_bind_eip ? [1] : []

      content {
        eip {
          operator_name = "Bgp" # 国内地域的 BGP 线路
          pay_mode      = "Traffic"
          bandwidth     = var.gpu_node_eip_bandwidth
        }
      }
    }
  }
}

# 集群建好以后，查出 GPU 节点的外网 IP，登录节点时不用再去控制台找地址。
# depends_on 的意思是：等集群创建完成后才做这次查询。
data "ucloud_instances" "gpu" {
  depends_on = [ucloud_uk8s_cluster.lab]
  vpc_id     = ucloud_vpc.uk8s.id
  name_regex = "^gpu-" # 节点名是“名字前缀-节点内网 IP”，例如 gpu-10-20-1-5
}
