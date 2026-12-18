module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 5.0"

  name               = local.prefix
  cidr               = "10.20.0.0/16"
  azs                = local.azs
  private_subnets    = ["10.20.0.0/19", "10.20.32.0/19", "10.20.64.0/19"]
  public_subnets     = ["10.20.96.0/22", "10.20.100.0/22", "10.20.104.0/22"]
  enable_nat_gateway = true
  single_nat_gateway = var.environment != "prod"
}

resource "aws_security_group" "alb" {
  name_prefix = "${local.prefix}-alb-"
  vpc_id      = module.vpc.vpc_id
  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = [module.vpc.vpc_cidr_block]
  }
}

resource "aws_security_group" "services" {
  name_prefix = "${local.prefix}-svc-"
  vpc_id      = module.vpc.vpc_id
  ingress {
    description     = "From the load balancer"
    from_port       = 3000
    to_port         = 8092
    protocol        = "tcp"
    security_groups = [aws_security_group.alb.id]
  }
  ingress {
    description = "Between services"
    from_port   = 8092
    to_port     = 8092
    protocol    = "tcp"
    self        = true
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}
