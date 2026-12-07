output "cluster_id" {
  description = "集群 ID，在控制台和 ucloud uk8s 命令里用它找到集群。"
  value       = ucloud_uk8s_cluster.lab.id
}

output "cluster_name" {
  description = "集群名称。"
  value       = ucloud_uk8s_cluster.lab.name
}

output "k8s_version" {
  description = "集群实际的 Kubernetes 版本。"
  value       = ucloud_uk8s_cluster.lab.k8s_version
}

output "api_server" {
  description = "集群内网的 APIServer 地址，只能在同一个 VPC 里访问。"
  value       = ucloud_uk8s_cluster.lab.api_server
}

output "external_api_server" {
  description = "外网 APIServer 地址。enable_external_api_server 为 false 时为空。"
  value       = ucloud_uk8s_cluster.lab.external_api_server
}

output "kubeconfig" {
  description = "内网 kubeconfig，复制到 GPU 节点上给 kubectl 用。查看命令：terraform output -raw kubeconfig"
  value       = ucloud_uk8s_cluster.lab.kubeconfig
  sensitive   = true
}

output "external_kubeconfig" {
  description = "外网 kubeconfig。enable_external_api_server 为 false 时为空。"
  value       = ucloud_uk8s_cluster.lab.external_kubeconfig
  sensitive   = true
}

output "node_password" {
  description = "GPU 节点的 SSH 密码（就是你填的 node_password）。"
  value       = var.node_password
  sensitive   = true
}

output "vpc_id" {
  description = "集群所在 VPC 的 ID。"
  value       = ucloud_vpc.uk8s.id
}

output "subnet_id" {
  description = "集群所在子网的 ID。"
  value       = ucloud_subnet.uk8s.id
}

output "gpu_node_name" {
  description = "GPU 节点的名字，也是这台云主机在控制台里的名字。"
  value       = try(one(data.ucloud_instances.gpu.instances).name, null)
}

output "gpu_node_public_ip" {
  description = "GPU 节点的外网 IP。在本机执行 ssh root@这个地址 登录节点。"
  value = try(one([
    for a in one(data.ucloud_instances.gpu.instances).ip_set : a.ip if a.internet_type == "Public"
  ]), null)
}
