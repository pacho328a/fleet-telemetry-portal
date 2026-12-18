# Target: one workload account of an AWS Control Tower landing zone. The accounts
# and guardrails themselves are provisioned by Control Tower, not here.
terraform {
  required_version = ">= 1.6"
  required_providers {
    aws = { source = "hashicorp/aws", version = "~> 5.0" }
  }
  # State belongs in an encrypted S3 bucket of the account: add a backend block.
}

provider "aws" {
  region = var.region
  default_tags { tags = { project = var.name, environment = var.environment } }
}

data "aws_availability_zones" "available" { state = "available" }

locals {
  prefix   = "${var.name}-${var.environment}"
  azs      = slice(data.aws_availability_zones.available.names, 0, 3)
  services = ["ingest", "processor", "api", "agent", "web"]
  public   = { ingest = 8090, api = 8091, web = 3000 } # behind the load balancer
}
