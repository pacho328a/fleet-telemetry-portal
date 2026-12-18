resource "aws_lb" "this" {
  name            = local.prefix
  security_groups = [aws_security_group.alb.id]
  subnets         = module.vpc.public_subnets
  idle_timeout    = 120 # above the 15 s SSE heartbeat and the model timeout
}

resource "aws_lb_target_group" "public" {
  for_each    = local.public
  name        = "${local.prefix}-${each.key}"
  port        = each.value
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = module.vpc.vpc_id
  health_check {
    path = each.key == "web" ? "/" : "/healthz"
  }
}

resource "aws_lb_listener" "https" {
  load_balancer_arn = aws_lb.this.arn
  port              = 443
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = var.certificate_arn
  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.public["web"].arn
  }
}

# The read API has no user authentication yet (see README): put Cognito or the
# corporate IdP in front with an authenticate-oidc action before exposing it.
resource "aws_lb_listener_rule" "paths" {
  for_each     = { ingest = ["/v1/positions"], api = ["/v1/*"] }
  listener_arn = aws_lb_listener.https.arn
  priority     = each.key == "ingest" ? 10 : 20
  condition {
    path_pattern { values = each.value }
  }
  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.public[each.key].arn
  }
}
