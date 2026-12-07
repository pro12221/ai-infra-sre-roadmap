provider "ucloud" {
  region     = var.region
  project_id = var.project_id

  # 密钥优先取 terraform.tfvars 里的 public_key / private_key；
  # 那里没写时，取环境变量 UCLOUD_PUBLIC_KEY / UCLOUD_PRIVATE_KEY。
  # 两种都不写，Terraform 会报错，不会去别的地方找。
  public_key  = var.public_key
  private_key = var.private_key
}
