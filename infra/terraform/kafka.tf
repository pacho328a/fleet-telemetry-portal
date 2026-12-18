resource "aws_security_group" "msk" {
  name_prefix = "${local.prefix}-msk-"
  vpc_id      = module.vpc.vpc_id
  ingress {
    from_port       = 9092
    to_port         = 9092
    protocol        = "tcp"
    security_groups = [aws_security_group.services.id]
  }
}

resource "aws_msk_configuration" "this" {
  name              = local.prefix
  server_properties = <<-PROPERTIES
    auto.create.topics.enable=false
    default.replication.factor=3
    min.insync.replicas=2
  PROPERTIES
}

# The services speak plaintext inside the private subnets. Moving to TLS with IAM
# authentication needs client support first: see the README limitations.
resource "aws_msk_cluster" "this" {
  cluster_name           = local.prefix
  kafka_version          = "3.8.x"
  number_of_broker_nodes = 3

  broker_node_group_info {
    instance_type   = "kafka.t3.small"
    client_subnets  = module.vpc.private_subnets
    security_groups = [aws_security_group.msk.id]
    storage_info {
      ebs_storage_info { volume_size = 100 }
    }
  }
  configuration_info {
    arn      = aws_msk_configuration.this.arn
    revision = aws_msk_configuration.this.latest_revision
  }
  encryption_info {
    encryption_in_transit {
      client_broker = "PLAINTEXT"
      in_cluster    = true
    }
  }
  client_authentication {
    unauthenticated = true
  }
}
