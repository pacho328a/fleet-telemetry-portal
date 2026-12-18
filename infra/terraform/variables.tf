variable "name" {
  type    = string
  default = "fleet"
}
variable "environment" {
  type    = string
  default = "dev"
}
variable "region" {
  type    = string
  default = "us-east-1"
}
variable "image_tag" {
  type    = string
  default = "latest"
}
variable "certificate_arn" {
  type        = string
  description = "ACM certificate for HTTPS on the load balancer."
}
variable "database_url_secret_arn" {
  type        = string
  description = "Secrets Manager secret with the TimescaleDB URL (Timescale Cloud over PrivateLink; RDS does not offer the extension)."
}
variable "ingest_api_key_secret_arn" {
  type        = string
  description = "Secrets Manager secret with the device API key."
}
variable "ollama_url" {
  type        = string
  description = "Model endpoint reachable from the VPC."
}
variable "public_url" {
  type        = string
  description = "HTTPS origin of the portal, for CORS."
}
