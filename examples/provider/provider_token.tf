provider "lakekeeper" {
  endpoint    = "http://localhost:8181"
  auth_method = "token"
  token       = var.lakekeeper_token
}

variable "lakekeeper_token" {
  type      = string
  sensitive = true
}
