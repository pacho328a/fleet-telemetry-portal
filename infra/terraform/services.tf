resource "aws_ecr_repository" "service" {
  for_each             = toset(local.services)
  name                 = "${local.prefix}/${each.key}"
  image_tag_mutability = "IMMUTABLE"
  image_scanning_configuration { scan_on_push = true }
}

resource "aws_ecs_cluster" "this" {
  name = local.prefix
}

resource "aws_service_discovery_private_dns_namespace" "this" {
  name = "${local.prefix}.internal"
  vpc  = module.vpc.vpc_id
}

resource "aws_service_discovery_service" "agent" {
  name = "agent"
  dns_config {
    namespace_id = aws_service_discovery_private_dns_namespace.this.id
    dns_records {
      type = "A"
      ttl  = 10
    }
  }
}

data "aws_iam_policy_document" "ecs_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "execution" {
  name               = "${local.prefix}-execution"
  assume_role_policy = data.aws_iam_policy_document.ecs_assume.json
}

resource "aws_iam_role_policy_attachment" "execution" {
  role       = aws_iam_role.execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

resource "aws_iam_role_policy" "secrets" {
  role = aws_iam_role.execution.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = "secretsmanager:GetSecretValue"
      Resource = [var.database_url_secret_arn, var.ingest_api_key_secret_arn]
    }]
  })
}

resource "aws_cloudwatch_log_group" "service" {
  for_each          = toset(local.services)
  name              = "/${local.prefix}/${each.key}"
  retention_in_days = 30
}

locals {
  brokers = aws_msk_cluster.this.bootstrap_brokers
  db      = [{ name = "DATABASE_URL", valueFrom = var.database_url_secret_arn }]
  environment = {
    ingest    = { KAFKA_BROKERS = local.brokers }
    processor = { KAFKA_BROKERS = local.brokers }
    api = {
      KAFKA_BROKERS = local.brokers
      AGENT_URL     = "http://agent.${local.prefix}.internal:8092"
      WEB_ORIGIN    = var.public_url
    }
    agent = { OLLAMA_URL = var.ollama_url }
    web   = {}
  }
  secrets = {
    ingest    = [{ name = "INGEST_API_KEY", valueFrom = var.ingest_api_key_secret_arn }]
    processor = local.db
    api       = local.db
    agent     = local.db
    web       = []
  }
  ports = { ingest = 8090, processor = null, api = 8091, agent = 8092, web = 3000 }
}

resource "aws_ecs_task_definition" "service" {
  for_each                 = toset(local.services)
  family                   = "${local.prefix}-${each.key}"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.execution.arn

  container_definitions = jsonencode([{
    name         = each.key
    image        = "${aws_ecr_repository.service[each.key].repository_url}:${var.image_tag}"
    essential    = true
    environment  = [for k, v in local.environment[each.key] : { name = k, value = v }]
    secrets      = local.secrets[each.key]
    portMappings = local.ports[each.key] == null ? [] : [{ containerPort = local.ports[each.key] }]
    logConfiguration = {
      logDriver = "awslogs"
      options = {
        awslogs-group         = aws_cloudwatch_log_group.service[each.key].name
        awslogs-region        = var.region
        awslogs-stream-prefix = each.key
      }
    }
  }])
}

resource "aws_ecs_service" "service" {
  for_each        = toset(local.services)
  name            = each.key
  cluster         = aws_ecs_cluster.this.id
  task_definition = aws_ecs_task_definition.service[each.key].arn
  desired_count   = contains(["ingest", "processor", "api"], each.key) ? 2 : 1
  launch_type     = "FARGATE"

  network_configuration {
    subnets         = module.vpc.private_subnets
    security_groups = [aws_security_group.services.id]
  }
  dynamic "load_balancer" {
    for_each = contains(keys(local.public), each.key) ? [each.key] : []
    content {
      target_group_arn = aws_lb_target_group.public[each.key].arn
      container_name   = each.key
      container_port   = local.public[each.key]
    }
  }
  dynamic "service_registries" {
    for_each = each.key == "agent" ? [1] : []
    content { registry_arn = aws_service_discovery_service.agent.arn }
  }
  depends_on = [aws_lb_listener_rule.paths]
}

resource "aws_appautoscaling_target" "ingest" {
  service_namespace  = "ecs"
  resource_id        = "service/${aws_ecs_cluster.this.name}/${aws_ecs_service.service["ingest"].name}"
  scalable_dimension = "ecs:service:DesiredCount"
  min_capacity       = 2
  max_capacity       = 10
}

resource "aws_appautoscaling_policy" "ingest_cpu" {
  name               = "${local.prefix}-ingest-cpu"
  policy_type        = "TargetTrackingScaling"
  service_namespace  = aws_appautoscaling_target.ingest.service_namespace
  resource_id        = aws_appautoscaling_target.ingest.resource_id
  scalable_dimension = aws_appautoscaling_target.ingest.scalable_dimension
  target_tracking_scaling_policy_configuration {
    target_value = 60
    predefined_metric_specification { predefined_metric_type = "ECSServiceAverageCPUUtilization" }
  }
}
